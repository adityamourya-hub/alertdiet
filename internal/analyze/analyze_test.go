package analyze_test

import (
	"fmt"
	"testing"

	"github.com/adityamourya-hub/alertdiet/internal/analyze"
	"github.com/adityamourya-hub/alertdiet/internal/history"
	"github.com/adityamourya-hub/alertdiet/internal/sim"
)

func ep(rule, node string, start, mins int64) history.Episode {
	l := map[string]string{"alertname": rule, "node": node}
	return history.Episode{Rule: rule, Series: history.SeriesKey(l), Labels: l, Start: start * 60, End: (start + mins) * 60}
}

// Every planted problem must be found, with the right kind of fix, and the
// healthy rules left alone, whatever the seed.
func TestFindsPlantedProblems(t *testing.T) {
	want := map[string]analyze.Kind{
		"HighCPU": analyze.Wait, "PodNotReady": analyze.Inhibit,
		"QueueBacklog": analyze.Hold, "CertExpiresSoon": analyze.Stale,
	}
	for seed := int64(1); seed <= 30; seed++ {
		resp, w, _ := sim.Generate(seed, 30)
		eps, w, err := history.Episodes(resp, w)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]analyze.Kind{}
		for _, f := range analyze.Run(eps, w, analyze.Default()).Findings {
			got[f.Rule] = f.Fix.Kind
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("seed %d: got %v, want %v", seed, got, want)
		}
	}
}

// Compares grouping with the truth, pair by pair.
func TestIncidentGrouping(t *testing.T) {
	var tp, fp, fn int
	for seed := int64(1); seed <= 10; seed++ {
		resp, w, truth := sim.Generate(seed, 30)
		eps, _, _ := history.Episodes(resp, w)
		ids, _ := analyze.Incidents(eps, analyze.Default())
		for i := range eps {
			for j := i + 1; j < len(eps); j++ {
				same := truth[fmt.Sprint(eps[i].Series, eps[i].Start)] == truth[fmt.Sprint(eps[j].Series, eps[j].Start)]
				switch got := ids[i] == ids[j]; {
				case got && same:
					tp++
				case got:
					fp++
				case same:
					fn++
				}
			}
		}
	}
	p, r := float64(tp)/float64(tp+fp), float64(tp)/float64(tp+fn)
	t.Logf("pairs: precision %.3f recall %.3f", p, r)
	if p < .9 || r < .9 {
		t.Errorf("grouping got worse: precision %.3f recall %.3f", p, r)
	}
}

func TestAlwaysOnAlertIsNotACause(t *testing.T) {
	var eps []history.Episode
	for i := int64(0); i < 30; i++ {
		eps = append(eps, ep("Real", "a", i*1000+10, 60))
	}
	eps = append([]history.Episode{ep("AlwaysOn", "a", 0, 30000)}, eps...)
	r := analyze.Run(eps, history.Window{Start: 0, End: 30000 * 60, Step: 60}, analyze.Default())
	for _, f := range r.Findings {
		if f.Rule == "Real" {
			t.Errorf("suggested %+v for a healthy rule", f.Fix)
		}
	}
}

func TestTooLittleEvidence(t *testing.T) {
	var eps []history.Episode
	for i := int64(0); i < 9; i++ {
		eps = append(eps, ep("Rare", "a", i*1000+10, 2))
	}
	if r := analyze.Run(eps, history.Window{End: 600000, Step: 60}, analyze.Default()); len(r.Findings) != 0 {
		t.Errorf("got %+v from 9 firings", r.Findings)
	}
}
