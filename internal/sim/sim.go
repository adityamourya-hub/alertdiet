// Package sim makes fake alert history with known problems, for demos and tests.
package sim

import (
	"fmt"
	"math"
	"math/rand"
	"sort"

	"github.com/adityamourya-hub/alertdiet/internal/history"
)

// End is a fixed time so the same seed always gives the same history.
const End = 1765843200

type firing struct {
	labels     map[string]string
	start, end int64
	incident   int
}

// Generate returns the history and, for each series and start time, the number
// of the incident that really caused it.
func Generate(seed int64, days int) (*history.Response, history.Window, map[string]int) {
	r := rand.New(rand.NewSource(seed))
	w := history.Window{Start: End - int64(days)*86400, End: End, Step: 60}
	var fs []firing
	inc := 0
	at := func() int64 { return w.Start + r.Int63n(w.End-w.Start)/60*60 }
	long := func(lo, hi int) int64 { return int64(lo+r.Intn(hi-lo)) * 60 }
	add := func(id int, name, sev string, s, d int64, kv ...string) {
		l := map[string]string{"alertname": name, "alertstate": "firing", "severity": sev}
		for i := 0; i < len(kv); i += 2 {
			l[kv[i]] = kv[i+1]
		}
		fs = append(fs, firing{l, s, s + max(60, d/60*60), id})
	}
	node := func() string { return fmt.Sprintf("node-%02d", r.Intn(40)) }
	svc := func() string { return fmt.Sprintf("svc-%02d", r.Intn(12)) }
	n := func(per30 int) int { return max(1, per30*days/30) }

	for i := 0; i < n(900); i++ { // mostly blips, a few real
		inc++
		d := int64(math.Exp(r.NormFloat64()*0.7+math.Log(2)) * 60)
		if r.Float64() < 0.05 {
			d = long(20, 90)
		}
		add(inc, "HighCPU", "warning", at(), d, "node", node())
	}
	for i := 0; i < n(30); i++ { // one cause, many symptoms
		inc++
		s, d, nd := at(), long(10, 60), node()
		add(inc, "NodeDown", "critical", s, d, "node", nd)
		for p := 0; p < 6+r.Intn(12); p++ {
			add(inc, "PodNotReady", "warning", s+int64(r.Intn(4))*60, d, "node", nd, "pod", fmt.Sprintf("app-%05d", r.Intn(99999)))
		}
	}
	for i := 0; i < n(15); i++ { // flapping
		inc++
		s, sv := at(), svc()
		for k := 0; k < 8+r.Intn(15); k++ {
			d := long(11, 25)
			add(inc, "QueueBacklog", "warning", s, d, "service", sv)
			s += d + long(2, 10)
		}
	}
	for i := 0; i < 3; i++ { // ignored for weeks
		inc++
		add(inc, "CertExpiresSoon", "warning", w.Start+int64(i+1)*86400, int64(days)*86400, "service", fmt.Sprintf("svc-%02d", i))
	}
	for i := 0; i < n(35); i++ { // healthy rules that must be left alone
		inc++
		add(inc, "HighErrorRate", "critical", at(), long(15, 120), "service", svc())
	}
	for i := 0; i < n(20); i++ {
		inc++
		add(inc, "DiskWillFill", "warning", at(), long(30, 240), "node", node())
	}

	samples := map[string]map[int64]int{}
	labels := map[string]map[string]string{}
	for _, f := range fs {
		k := history.SeriesKey(f.labels)
		labels[k] = f.labels
		if samples[k] == nil {
			samples[k] = map[int64]int{}
		}
		for t := f.start; t < f.end && t <= w.End; t += w.Step {
			if _, ok := samples[k][t]; !ok {
				samples[k][t] = f.incident
			}
		}
	}
	resp := &history.Response{Status: "success"}
	resp.Data.ResultType = "matrix"
	truth := map[string]int{}
	keys := make([]string, 0, len(samples))
	for k := range samples {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		ts := make([]int64, 0, len(samples[k]))
		for t, id := range samples[k] {
			ts = append(ts, t)
			truth[fmt.Sprint(k, t)] = id
		}
		sort.Slice(ts, func(i, j int) bool { return ts[i] < ts[j] })
		s := history.Series{Metric: labels[k]}
		for _, t := range ts {
			s.Values = append(s.Values, [2]any{float64(t), "1"})
		}
		resp.Data.Result = append(resp.Data.Result, s)
	}
	return resp, w, truth
}

// Rules returns the made-up current settings of the fake alert rules.
func Rules() map[string][]history.Rule {
	return map[string][]history.Rule{
		"HighCPU":         {{File: "rules/nodes.yml", Group: "nodes", For: 300}},
		"PodNotReady":     {{File: "rules/pods.yml", Group: "pods", For: 120}},
		"QueueBacklog":    {{File: "rules/queues.yml", Group: "queues", For: 300}},
		"CertExpiresSoon": {{File: "rules/certs.yml", Group: "certs"}},
	}
}
