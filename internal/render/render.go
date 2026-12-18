// Package render prints a report for people.
package render

import (
	"fmt"
	"io"
	"strings"

	"github.com/adityamourya-hub/alertdiet/internal/analyze"
)

func pct(f float64) string { return fmt.Sprintf("%.0f%%", f*100) }

// dur writes seconds the way Prometheus rules do.
func dur(s int64) string {
	out := ""
	for _, u := range []struct {
		n int64
		s string
	}{{86400, "d"}, {3600, "h"}, {60, "m"}, {1, "s"}} {
		if s >= u.n {
			out += fmt.Sprint(s/u.n) + u.s
			s %= u.n
		}
	}
	if out == "" {
		return "0s"
	}
	return out
}

type advice struct{ problem, change, yaml, cost string }

func explain(f analyze.Finding, short int64) advice {
	x := f.Fix
	switch x.Kind {
	case analyze.Wait:
		a := advice{
			problem: pct(f.Evidence) + " of firings cleared by themselves within " + dur(short),
			change:  "in the Prometheus rule, add " + dur(x.Secs) + " to the current `for:` value",
			cost:    fmt.Sprintf("the other %d alerts would arrive %s later", f.Firings-f.Removed, dur(x.Secs)),
		}
		if f.Set > 0 {
			a.change = "in the Prometheus rule, change `for:` from " + dur(f.Set-x.Secs) + " to " + dur(f.Set)
			a.yaml = "for: " + dur(f.Set)
		}
		return a
	case analyze.Hold:
		a := advice{
			problem: pct(f.Evidence) + " of firings were the same alert coming back soon after clearing",
			change:  "in the Prometheus rule, add " + dur(x.Secs) + " to `keep_firing_for:`",
			yaml:    "keep_firing_for: " + dur(x.Secs),
			cost:    "alerts would show as resolved " + dur(x.Secs) + " later",
		}
		if f.Set > 0 {
			a.change = "in the Prometheus rule, set `keep_firing_for:`"
			a.yaml = "keep_firing_for: " + dur(f.Set)
		}
		return a
	case analyze.Inhibit:
		return advice{
			problem: fmt.Sprintf("%s of firings happened while %s was firing on the same %s", pct(f.Evidence), x.Cause, x.Equal),
			change:  "in Alertmanager, add an inhibit rule",
			yaml: fmt.Sprintf("inhibit_rules:\n  - source_matchers: ['alertname=%q']\n    target_matchers: ['alertname=%q']\n    equal: ['%s']",
				x.Cause, f.Rule, x.Equal),
			cost: fmt.Sprintf("you would not be told about a separate %s problem while %s is firing there", f.Rule, x.Cause),
		}
	default:
		return advice{
			problem: "it stays on for a day or more at a time, so people learn to ignore it",
			change:  "fix the cause, or delete the rule",
		}
	}
}

func where(f analyze.Finding) string {
	if f.File == "" {
		return ""
	}
	return f.File + " (group " + f.Group + ")"
}

func summary(r analyze.Report) string {
	s := fmt.Sprintf("%d alerts in %.0f days, from %d rules, look like %d separate incidents", r.Firings, r.Days, r.Rules, r.Incidents)
	if r.Acted > 0 {
		s += fmt.Sprintf("; %d were acknowledged or snoozed by someone and are never counted as removable", r.Acted)
	}
	return s
}

func checked(r analyze.Report) string {
	k := r.Check
	if k == nil {
		return "There was not enough history to check the fixes on newer data."
	}
	return fmt.Sprintf("Check on newer data: fixes learned from the older 70%% of the history removed %s there, and %s of the %d alerts in the newest 30%%, which they had not seen.",
		pct(k.PredictedShare), pct(k.ActualShare), k.Firings)
}

const (
	none    = "No clearly noisy rules found."
	careful = "CAREFUL: this rule is marked critical; check past incidents before changing it"
	footer  = "This report sees when alerts fired, not whether someone acted on them. Review each fix with the team that owns the rule."
)

// Text writes the report for a terminal.
func Text(w io.Writer, r analyze.Report, top int) {
	fmt.Fprintln(w, summary(r))
	if len(r.Findings) == 0 {
		fmt.Fprintln(w, "\n"+none)
		return
	}
	fmt.Fprintf(w, "The fixes below would remove %d of them (%s)\n", r.Removed, pct(r.Noise()))
	for i, f := range r.Findings {
		if i == top {
			fmt.Fprintf(w, "\n...and %d more (use -top to see them)\n", len(r.Findings)-top)
			break
		}
		a := explain(f, r.Short)
		fmt.Fprintf(w, "\n%d. %s: %d alerts, %d removable\n", i+1, f.Rule, f.Firings, f.Removed)
		if s := where(f); s != "" {
			fmt.Fprintln(w, "   Where:   "+s)
		}
		if f.Acted > 0 {
			fmt.Fprintf(w, "   Kept:    %s of its firings were acknowledged or snoozed, so the fix leaves those alone\n", pct(f.Acted))
		}
		fmt.Fprintf(w, "   Problem: %s\n   Fix:     %s\n", a.problem, a.change)
		if a.yaml != "" {
			fmt.Fprintln(w, "              "+strings.ReplaceAll(a.yaml, "\n", "\n              "))
		}
		if a.cost != "" {
			fmt.Fprintln(w, "   Cost:    "+a.cost)
		}
		if f.Critical {
			fmt.Fprintln(w, "   "+careful)
		}
	}
	fmt.Fprintf(w, "\n%s\n\n%s\n", checked(r), footer)
}

// Markdown writes the report for an issue, pull request or wiki page.
func Markdown(w io.Writer, r analyze.Report, top int) {
	fmt.Fprintf(w, "# Alert noise report\n\n%s.\n\n", summary(r))
	if len(r.Findings) == 0 {
		fmt.Fprintln(w, none)
		return
	}
	fmt.Fprintf(w, "The fixes below would remove **%d of them (%s)**.\n\n", r.Removed, pct(r.Noise()))
	show := r.Findings[:min(top, len(r.Findings))]
	fmt.Fprintln(w, "| Rule | Alerts | Removable | Fix |\n|---|---:|---:|---|")
	for _, f := range show {
		fmt.Fprintf(w, "| %s | %d | %d | %s |\n", f.Rule, f.Firings, f.Removed, f.Fix.Kind)
	}
	for _, f := range show {
		a := explain(f, r.Short)
		fmt.Fprintf(w, "\n## %s\n\n", f.Rule)
		if f.Critical {
			fmt.Fprintf(w, "**%s.**\n\n", careful)
		}
		if s := where(f); s != "" {
			fmt.Fprintf(w, "- **Where:** `%s`\n", s)
		}
		if f.Acted > 0 {
			fmt.Fprintf(w, "- **Kept:** %s of its firings were acknowledged or snoozed, so the fix leaves those alone\n", pct(f.Acted))
		}
		fmt.Fprintf(w, "- **Problem:** %s\n- **Fix:** %s\n", a.problem, a.change)
		if a.cost != "" {
			fmt.Fprintf(w, "- **Cost:** %s\n", a.cost)
		}
		if a.yaml != "" {
			fmt.Fprintf(w, "\n```yaml\n%s\n```\n", a.yaml)
		}
	}
	if n := len(r.Findings) - len(show); n > 0 {
		fmt.Fprintf(w, "\n%d more rules are not shown.\n", n)
	}
	fmt.Fprintf(w, "\n---\n\n%s\n\n%s\n", checked(r), footer)
}
