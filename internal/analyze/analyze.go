// Package analyze finds noisy alert rules and the change that would quiet them.
package analyze

import (
	"sort"

	"github.com/adityamourya-hub/alertdiet/internal/acks"
	"github.com/adityamourya-hub/alertdiet/internal/history"
)

const day = 86400

type Config struct {
	Scope       []string // labels that tie alerts to the same thing
	Ignore      []string // rules to leave out of the report
	Short       int64    // a firing this short cleared by itself
	JoinWindow  int64    // how close alerts must start to be one incident
	FlapGap     int64    // firing again within this gap is flapping
	MinFirings  int      // fewer firings than this is too little evidence
	TrainShare  float64  // share of history used to learn fixes in the check
	CoverShare  float64  // share of firings another alert must explain
	ProblemRate float64  // share of firings that must be short or flapping
}

func Default() Config {
	return Config{
		Scope: []string{"node", "instance", "pod", "service"},
		Short: 600, JoinWindow: 300, FlapGap: 900, MinFirings: 10,
		TrainShare: 0.7, CoverShare: 0.8, ProblemRate: 0.5,
	}
}

type Kind string

const (
	Wait    Kind = "wait"    // add to "for"
	Hold    Kind = "hold"    // set keep_firing_for
	Inhibit Kind = "inhibit" // silence while a cause fires
	Stale   Kind = "stale"   // fires for days; nobody is fixing it
)

type Fix struct {
	Kind  Kind   `json:"kind"`
	Secs  int64  `json:"seconds,omitempty"`
	Cause string `json:"cause,omitempty"`
	Equal string `json:"equal_label,omitempty"`
	Rule  string `json:"rule"`
}

type Finding struct {
	Rule     string  `json:"rule"`
	Firings  int     `json:"firings"`
	Removed  int     `json:"removed"`
	Evidence float64 `json:"evidence_share"` // share of firings showing the problem
	Acted    float64 `json:"acted_share,omitempty"`
	Critical bool    `json:"critical"`
	Fix      Fix     `json:"fix"`
	// Filled in by Locate when the current rules are known.
	File  string `json:"file,omitempty"`
	Group string `json:"group,omitempty"`
	// Set is the exact new value for the rule, in seconds.
	Set int64 `json:"set_seconds,omitempty"`
}

// Locate adds where each rule is defined and the exact value to set. A name
// with several definitions is skipped, because the right one is unknown.
func (r *Report) Locate(rules map[string][]history.Rule) {
	for i := range r.Findings {
		f := &r.Findings[i]
		defs := rules[f.Rule]
		if len(defs) != 1 {
			continue
		}
		f.File, f.Group = defs[0].File, defs[0].Group
		switch f.Fix.Kind {
		case Wait:
			f.Set = defs[0].For + f.Fix.Secs
		case Hold:
			// A firing gap is measured after any hold already in place.
			f.Set = defs[0].KeepFor + f.Fix.Secs
		}
	}
}

// Noise is the share of alerts the fixes would remove, from 0 to 1.
func (r Report) Noise() float64 { return ratio(r.Removed, r.Firings) }

// Check reports fixes learned on older history and applied to newer history.
type Check struct {
	Rules          int     `json:"rules"`
	Firings        int     `json:"firings"`
	Removed        int     `json:"removed"`
	PredictedShare float64 `json:"predicted_share"`
	ActualShare    float64 `json:"actual_share"`
}

type Report struct {
	Days      float64   `json:"days"`
	Short     int64     `json:"short_seconds"`
	Firings   int       `json:"firings"`
	Acted     int       `json:"acted_firings,omitempty"`
	Rules     int       `json:"rules"`
	Incidents int       `json:"incidents"`
	Removed   int       `json:"removed"`
	Findings  []Finding `json:"findings"`
	Check     *Check    `json:"check,omitempty"`
}

// MarkActed flags each firing that a person responded to while it fired, or
// within grace after it cleared. It returns how many firings were flagged.
func MarkActed(eps []history.Episode, responses []acks.Ack, grace int64) int {
	n := 0
	for i := range eps {
		e := &eps[i]
		for _, a := range responses {
			if a.Alert == e.Rule && a.At >= e.Start && a.At <= e.End+grace && matches(a.Labels, e.Labels) {
				e.Acted = true
				n++
				break
			}
		}
	}
	return n
}

// matches checks a response's labels against a firing's. A label the firing
// does not have is ignored, so an extra note column cannot block a match.
func matches(want, have map[string]string) bool {
	for k, v := range want {
		if hv, ok := have[k]; ok && hv != v {
			return false
		}
	}
	return true
}

// Run analyses the whole history.
func Run(eps []history.Episode, w history.Window, c Config) Report {
	r := Report{Days: w.Days(), Short: c.Short, Firings: len(eps), Rules: len(byRule(eps))}
	for _, e := range eps {
		if e.Acted {
			r.Acted++
		}
	}
	_, r.Incidents = Incidents(eps, c)
	r.Findings = find(eps, w, c)
	r.Removed = removedBy(eps, fixes(r.Findings), c)
	r.Check = check(eps, w, c)
	return r
}

func fixes(fs []Finding) []Fix {
	out := make([]Fix, len(fs))
	for i, f := range fs {
		out[i] = f.Fix
	}
	return out
}

func byRule(eps []history.Episode) map[string][]int {
	m := map[string][]int{}
	for i, e := range eps {
		m[e.Rule] = append(m[e.Rule], i)
	}
	return m
}

func shared(a, b history.Episode, scope []string) string {
	for _, l := range scope {
		if v := a.Labels[l]; v != "" && v == b.Labels[l] {
			return l
		}
	}
	return ""
}

// Incidents groups firings that overlap or start close together on the same
// thing. It returns an incident number per episode and the incident count.
func Incidents(eps []history.Episode, c Config) ([]int, int) {
	ids := make([]int, len(eps))
	end := []int64{}
	latest := map[string]int{} // scope label and value -> newest incident
	for i, e := range eps {
		keys := []string{"series\x00" + e.Series}
		for _, l := range c.Scope {
			if v := e.Labels[l]; v != "" {
				keys = append(keys, l+"\x00"+v)
			}
		}
		id := -1
		for n, k := range keys {
			gap := c.JoinWindow
			if n == 0 { // the same alert coming back is the same problem
				gap = c.FlapGap
			}
			if j, ok := latest[k]; ok && e.Start <= end[j]+gap && j > id {
				id = j
			}
		}
		if id < 0 {
			id = len(end)
			end = append(end, e.Start)
		}
		// Alerts that fire for days must not swallow everything after them.
		if e.Duration() < day {
			end[id] = max(end[id], e.End)
		}
		ids[i] = id
		for _, k := range keys {
			latest[k] = max(latest[k], id)
		}
	}
	return ids, len(end)
}

func find(eps []history.Episode, w history.Window, c Config) []Finding {
	rules := byRule(eps)
	var out []Finding
	ignored := map[string]bool{}
	for _, n := range c.Ignore {
		ignored[n] = true
	}
	for name, idx := range rules {
		if ignored[name] {
			continue
		}
		f := Finding{Rule: name, Firings: len(idx)}
		long, acted := 0, 0
		// open holds the firings nobody responded to; only those may be changed.
		var open []int
		for _, i := range idx {
			if s := eps[i].Labels["severity"]; s == "critical" || s == "page" {
				f.Critical = true
			}
			if eps[i].Duration() >= day {
				long++
			}
			if eps[i].Acted {
				acted++
			} else {
				open = append(open, i)
			}
		}
		f.Acted = ratio(acted, len(idx))
		if share := ratio(long, len(idx)); share >= c.ProblemRate {
			f.Evidence, f.Fix = share, Fix{Kind: Stale, Rule: name}
			out = append(out, f)
			continue
		}
		if len(open) < c.MinFirings {
			continue
		}
		best := 0
		consider := func(fix Fix, evidence float64, ok bool) {
			if !ok {
				return
			}
			// Refuse any change that would delay or hide a firing someone responded to.
			if countBy(eps, []Fix{fix}, c, func(e history.Episode) bool { return e.Acted }) > 0 {
				return
			}
			if n := removedBy(eps, []Fix{fix}, c); n > best {
				best, f.Removed, f.Evidence, f.Fix = n, n, evidence, fix
			}
		}
		// Order matters on ties: silencing a symptom delays nothing.
		consider(inhibit(eps, rules, name, open, w, c))
		consider(hold(eps, open, c))
		consider(wait(eps, open, c))
		if best > 0 {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Removed != out[j].Removed {
			return out[i].Removed > out[j].Removed
		}
		return out[i].Rule < out[j].Rule
	})
	return dropCycles(out)
}

// dropCycles stops two rules from silencing each other.
func dropCycles(fs []Finding) []Finding {
	silenced := map[string]bool{}
	causes := map[string]bool{}
	var out []Finding
	for _, f := range fs {
		if f.Fix.Kind == Inhibit {
			if silenced[f.Fix.Cause] || causes[f.Rule] {
				continue
			}
			silenced[f.Rule], causes[f.Fix.Cause] = true, true
		}
		out = append(out, f)
	}
	return out
}

func wait(eps []history.Episode, idx []int, c Config) (Fix, float64, bool) {
	var d []int64
	for _, i := range idx {
		if e := eps[i]; !e.Cut && e.Duration() <= c.Short {
			d = append(d, e.Duration())
		}
	}
	share := ratio(len(d), len(idx))
	if share < c.ProblemRate {
		return Fix{}, 0, false
	}
	return Fix{Kind: Wait, Rule: eps[idx[0]].Rule, Secs: roundUp(quantile(d, .9))}, share, true
}

func hold(eps []history.Episode, idx []int, c Config) (Fix, float64, bool) {
	var gaps []int64
	last := map[string]int64{}
	for _, i := range idx {
		e := eps[i]
		if end, ok := last[e.Series]; ok && e.Start-end <= c.FlapGap {
			gaps = append(gaps, e.Start-end)
		}
		last[e.Series] = e.End
	}
	share := ratio(len(gaps), len(idx))
	if share < c.ProblemRate {
		return Fix{}, 0, false
	}
	return Fix{Kind: Hold, Rule: eps[idx[0]].Rule, Secs: roundUp(quantile(gaps, .9))}, share, true
}

func covers(b, a history.Episode, c Config) bool {
	return b.Start <= a.Start+c.JoinWindow && b.End >= a.Start
}

func inhibit(eps []history.Episode, rules map[string][]int, name string, idx []int, w history.Window, c Config) (Fix, float64, bool) {
	var best Fix
	bestShare := 0.0
	names := make([]string, 0, len(rules))
	for n := range rules {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, cause := range names {
		// A cause should fire less often than the symptoms it creates.
		if cause == name || len(rules[cause]) >= len(idx) {
			continue
		}
		for _, l := range c.Scope {
			by := map[string][]history.Episode{}
			for _, j := range rules[cause] {
				if v := eps[j].Labels[l]; v != "" {
					by[v] = append(by[v], eps[j])
				}
			}
			hit, chance := 0, 0.0
			for _, i := range idx {
				var active int64
				ok := false
				for _, b := range by[eps[i].Labels[l]] {
					active += b.Duration() + c.JoinWindow
					ok = ok || covers(b, eps[i], c)
				}
				if ok {
					hit++
				}
				chance += min(1, float64(active)/float64(max(1, w.End-w.Start)))
			}
			share := ratio(hit, len(idx))
			// An alert that is nearly always on overlaps everything by luck.
			if share >= c.CoverShare && share >= 3*chance/float64(len(idx)) && share > bestShare {
				bestShare, best = share, Fix{Kind: Inhibit, Rule: name, Cause: cause, Equal: l}
			}
		}
	}
	return best, bestShare, bestShare > 0
}

// removedBy counts firings that would not have notified anyone, leaving out
// firings a person responded to.
func removedBy(eps []history.Episode, fs []Fix, c Config) int {
	return countBy(eps, fs, c, func(e history.Episode) bool { return !e.Acted })
}

// countBy counts the firings a fix would change, among those keep accepts.
func countBy(eps []history.Episode, fs []Fix, c Config, keep func(history.Episode) bool) int {
	rules := byRule(eps)
	n := 0
	for _, f := range fs {
		held := map[string]int64{}
		for _, i := range rules[f.Rule] {
			e := eps[i]
			switch f.Kind {
			case Wait:
				if !e.Cut && e.Duration() <= f.Secs && keep(e) {
					n++
				}
			case Hold:
				if end, ok := held[e.Series]; ok && e.Start-end <= f.Secs && keep(e) {
					n++
				}
				held[e.Series] = e.End
			case Inhibit:
				if !keep(e) {
					continue
				}
				for _, j := range rules[f.Cause] {
					if eps[j].Labels[f.Equal] == e.Labels[f.Equal] && e.Labels[f.Equal] != "" && covers(eps[j], e, c) {
						n++
						break
					}
				}
			}
		}
	}
	return n
}

func check(eps []history.Episode, w history.Window, c Config) *Check {
	split := w.Start + int64(float64(w.End-w.Start)*c.TrainShare)
	var old, recent []history.Episode
	for _, e := range eps {
		if e.Start < split {
			// Do not let the learning half see past the split.
			if e.End > split {
				e.End, e.Cut = split, true
			}
			old = append(old, e)
		} else {
			recent = append(recent, e)
		}
	}
	fs := fixes(find(old, history.Window{Start: w.Start, End: split, Step: w.Step}, c))
	if len(fs) == 0 || len(recent) == 0 {
		return nil
	}
	k := &Check{Rules: len(fs), Firings: len(recent), Removed: removedBy(recent, fs, c)}
	k.PredictedShare = ratio(removedBy(old, fs, c), len(old))
	k.ActualShare = ratio(k.Removed, k.Firings)
	return k
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

func quantile(v []int64, q float64) int64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]int64(nil), v...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	i := int(q*float64(len(s))+0.999999) - 1
	return s[max(0, min(i, len(s)-1))]
}

// roundUp picks a round number of minutes a person would write in a rule.
func roundUp(s int64) int64 {
	for _, m := range []int64{1, 2, 3, 5, 10, 15, 20, 30} {
		if s <= m*60 {
			return m * 60
		}
	}
	return (s + 59) / 60 * 60
}
