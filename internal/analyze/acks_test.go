package analyze_test

import (
	"testing"

	"github.com/adityamourya-hub/alertdiet/internal/acks"
	"github.com/adityamourya-hub/alertdiet/internal/analyze"
	"github.com/adityamourya-hub/alertdiet/internal/history"
)

// blips makes 30 two-minute firings of "Blip" on node n1, one an hour apart,
// plus, if long is set, one fifteen-minute firing at the end.
func blips(long bool) ([]history.Episode, history.Window) {
	var eps []history.Episode
	for i := int64(0); i < 30; i++ {
		eps = append(eps, ep("Blip", "n1", i*60, 2))
	}
	if long {
		eps = append(eps, ep("Blip", "n1", 30*60, 15))
	}
	return eps, history.Window{Start: 0, End: 31 * 3600, Step: 60}
}

func findingFor(r analyze.Report, rule string) (analyze.Finding, bool) {
	for _, f := range r.Findings {
		if f.Rule == rule {
			return f, true
		}
	}
	return analyze.Finding{}, false
}

func TestBlipIsFoundWithoutAcks(t *testing.T) {
	eps, w := blips(false)
	f, ok := findingFor(analyze.Run(eps, w, analyze.Default()), "Blip")
	if !ok || f.Fix.Kind != analyze.Wait {
		t.Fatalf("want a wait fix for Blip, got %+v (found %v)", f, ok)
	}
}

// Someone acknowledged a blip, so waiting longer would delay a page they saw.
func TestAckedBlipBlocksWaitFix(t *testing.T) {
	eps, w := blips(false)
	if n := analyze.MarkActed(eps, []acks.Ack{{Alert: "Blip", At: 0}}, 300); n != 1 {
		t.Fatalf("MarkActed flagged %d firings, want 1", n)
	}
	if _, ok := findingFor(analyze.Run(eps, w, analyze.Default()), "Blip"); ok {
		t.Fatal("a fix was suggested that would delay an acknowledged firing")
	}
}

// Acknowledging a long firing does not stop the wait fix for the blips.
func TestAckOnLongFiringKeepsWaitFix(t *testing.T) {
	eps, w := blips(true)
	analyze.MarkActed(eps, []acks.Ack{{Alert: "Blip", At: 30 * 60 * 60}}, 300)
	r := analyze.Run(eps, w, analyze.Default())
	f, ok := findingFor(r, "Blip")
	if !ok || f.Fix.Kind != analyze.Wait {
		t.Fatalf("want a wait fix for Blip, got %+v (found %v)", f, ok)
	}
	if f.Removed != 30 {
		t.Errorf("removed %d, want the 30 unacknowledged blips", f.Removed)
	}
	if r.Acted != 1 {
		t.Errorf("report counts %d acted firings, want 1", r.Acted)
	}
}

// A response for another node must not count for this one.
func TestAckLabelsMustMatch(t *testing.T) {
	eps, _ := blips(false)
	n := analyze.MarkActed(eps, []acks.Ack{{Alert: "Blip", At: 0, Labels: map[string]string{"node": "n2"}}}, 300)
	if n != 0 {
		t.Fatalf("a response for node n2 matched %d firings on n1", n)
	}
	// An empty label matches any node; an extra column the firings lack is ignored.
	n = analyze.MarkActed(eps, []acks.Ack{{Alert: "Blip", At: 0, Labels: map[string]string{"note": "x"}}}, 300)
	if n != 1 {
		t.Fatalf("unknown label blocked a match: flagged %d", n)
	}
}
