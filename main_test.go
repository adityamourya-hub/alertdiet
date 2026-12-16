package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adityamourya-hub/alertdiet/internal/analyze"
	"github.com/adityamourya-hub/alertdiet/internal/sim"
)

const rulesJSON = `{"status":"success","data":{"groups":[{"name":"g","file":"a.yml","rules":[
 {"type":"alerting","name":"HighCPU","duration":600},
 {"type":"alerting","name":"QueueBacklog","duration":0,"keepFiringFor":300},
 {"type":"recording","name":"x"}]}]}}`

func call(args ...string) (string, string, error) {
	var out, errOut bytes.Buffer
	err := run(args, strings.NewReader(""), &out, &errOut)
	return out.String(), errOut.String(), err
}

func wants(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(got, s) {
			t.Errorf("missing %q in:\n%s", s, got)
		}
	}
}

func saved(t *testing.T) (hist, rules string) {
	t.Helper()
	d := t.TempDir()
	hist, rules = filepath.Join(d, "h.json"), filepath.Join(d, "r.json")
	data, _, err := call("simulate")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(hist, []byte(data), 0o600)
	os.WriteFile(rules, []byte(rulesJSON), 0o600)
	return
}

func TestExactValuesAddToCurrentOnes(t *testing.T) {
	h, r := saved(t)
	out, _, err := call("report", "-file", h, "-rules", r)
	if err != nil {
		t.Fatal(err)
	}
	wants(t, out, "a.yml (group g)", "from 10m to 15m", "for: 15m", "keep_firing_for: 15m")
}

func TestFormatsAndFilters(t *testing.T) {
	out, _, err := call("demo", "-format", "markdown", "-ignore", "HighCPU")
	if err != nil {
		t.Fatal(err)
	}
	wants(t, out, "# Alert noise report", "```yaml\ninhibit_rules:")
	if strings.Contains(out, "HighCPU") {
		t.Error("ignored rule is in the report")
	}
	out, _, err = call("demo", "-json")
	var rep analyze.Report
	if err != nil || json.Unmarshal([]byte(out), &rep) != nil || len(rep.Findings) != 4 {
		t.Errorf("bad JSON report: %v\n%s", err, out)
	}
}

func TestFailAbove(t *testing.T) {
	if _, _, err := call("demo", "-fail-above", "50"); !errors.Is(err, errNoisy) {
		t.Errorf("want errNoisy, got %v", err)
	}
	if _, _, err := call("demo", "-fail-above", "99"); err != nil {
		t.Error(err)
	}
}

// A server without the rules API must still give a report.
func TestServer(t *testing.T) {
	resp, _, _ := sim.Generate(1, 30)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Scope-OrgID") != "team-a" {
			t.Error("header missing")
		}
		if r.URL.Path != "/prom/api/v1/query_range" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()
	out, warn, err := call("report", "-url", srv.URL+"/prom", "-days", "1", "-header", "X-Scope-OrgID: team-a")
	if err != nil {
		t.Fatal(err)
	}
	wants(t, out, "1437 alerts")
	wants(t, warn, "could not read current rules")
}

func TestBadInput(t *testing.T) {
	t.Setenv("PROMETHEUS_URL", "")
	for _, a := range [][]string{{"nope"}, {"report"}, {"demo", "-days", "0"}, {"demo", "-format", "xml"}, {"demo", "extra"}, {"report", "-file", "missing.json"}, {"report", "-url", "x", "-header", "bad"}} {
		if _, _, err := call(a...); err == nil {
			t.Errorf("%v was accepted", a)
		}
	}
}
