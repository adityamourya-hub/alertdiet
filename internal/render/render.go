// Package render prints a report for people.
package render

import (
	"fmt"
	"io"

	"github.com/adityamourya-hub/alertdiet/internal/analyze"
)

func mins(s int64) string  { return fmt.Sprintf("%dm", s/60) }
func pct(f float64) string { return fmt.Sprintf("%.0f%%", f*100) }

func share(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

// Explain gives the problem, the change and its cost in plain words.
func Explain(f analyze.Finding) (problem, change, cost string) {
	x := f.Fix
	switch x.Kind {
	case analyze.Wait:
		return pct(f.Evidence) + " of firings cleared by themselves within 10 minutes",
			fmt.Sprintf("in the Prometheus rule, add %s to the current `for:` value", mins(x.Secs)),
			fmt.Sprintf("the other %d alerts would arrive %s later", f.Firings-f.Removed, mins(x.Secs))
	case analyze.Hold:
		return pct(f.Evidence) + " of firings were the same alert coming back soon after clearing",
			fmt.Sprintf("in the Prometheus rule, set `keep_firing_for: %s`", mins(x.Secs)),
			fmt.Sprintf("alerts would show as resolved %s later", mins(x.Secs))
	case analyze.Inhibit:
		return fmt.Sprintf("%s of firings happened while %s was firing on the same %s", pct(f.Evidence), x.Cause, x.Equal),
			fmt.Sprintf("in Alertmanager, add an inhibit rule:\n"+
				"           inhibit_rules:\n"+
				"             - source_matchers: ['alertname=%q']\n"+
				"               target_matchers: ['alertname=%q']\n"+
				"               equal: ['%s']", x.Cause, f.Rule, x.Equal),
			fmt.Sprintf("you would not be told about a separate %s problem while %s is firing there", f.Rule, x.Cause)
	default:
		return "it stays on for a day or more at a time, so people learn to ignore it",
			"fix the cause, or delete the rule", ""
	}
}

// Text writes the report.
func Text(w io.Writer, r analyze.Report, top int) {
	fmt.Fprintf(w, "%d alerts in %.0f days, from %d rules, look like %d separate incidents\n", r.Firings, r.Days, r.Rules, r.Incidents)
	if len(r.Findings) == 0 {
		fmt.Fprintln(w, "\nNo clearly noisy rules found.")
		return
	}
	fmt.Fprintf(w, "The fixes below would remove %d of them (%s)\n", r.Removed, pct(share(r.Removed, r.Firings)))
	for i, f := range r.Findings {
		if i == top {
			fmt.Fprintf(w, "\n...and %d more (use -top to see them)\n", len(r.Findings)-top)
			break
		}
		p, c, cost := Explain(f)
		fmt.Fprintf(w, "\n%d. %s: %d alerts, %d removable\n", i+1, f.Rule, f.Firings, f.Removed)
		fmt.Fprintf(w, "   Problem: %s\n   Fix:     %s\n", p, c)
		if cost != "" {
			fmt.Fprintf(w, "   Cost:    %s\n", cost)
		}
		if f.Critical {
			fmt.Fprintln(w, "   CAREFUL: this rule is marked critical; check past incidents before changing it")
		}
	}
	if k := r.Check; k != nil {
		fmt.Fprintf(w, "\nCheck on newer data: fixes learned from the older 70%% of the history removed %s there,\nand %s of the %d alerts in the newest 30%%, which they had not seen.\n", pct(k.PredictedShare), pct(k.ActualShare), k.Firings)
	}
	fmt.Fprintln(w, "\nThis report sees when alerts fired, not whether someone acted on them.\nReview each fix with the team that owns the rule.")
}
