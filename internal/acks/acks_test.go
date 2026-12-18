package acks

import (
	"strings"
	"testing"
)

func TestReadsTimesAndLabels(t *testing.T) {
	in := "alert,time,node\n" +
		"HighCPU,2026-12-01T10:00:00Z,web-3\n" +
		"HighCPU,1796119200,\n"
	got, err := Read(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d rows, want 2", len(got))
	}
	if got[0].At != 1796119200 || got[1].At != 1796119200 {
		t.Errorf("times %d and %d, want both 1796119200", got[0].At, got[1].At)
	}
	if got[0].Labels["node"] != "web-3" {
		t.Errorf("node label %q, want web-3", got[0].Labels["node"])
	}
	if _, ok := got[1].Labels["node"]; ok {
		t.Error("an empty node cell should not be a label")
	}
}

func TestRejectsBadInput(t *testing.T) {
	cases := map[string]string{
		"no alert column": "name,time\nX,1764583200\n",
		"bad time":        "alert,time\nX,yesterday\n",
		"empty alert":     "alert,time\n,1764583200\n",
		"no rows":         "alert,time\n",
	}
	for name, in := range cases {
		if _, err := Read(strings.NewReader(in)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestErrorNamesTheLine(t *testing.T) {
	_, err := Read(strings.NewReader("alert,time\nX,1764583200\nY,never\n"))
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("want an error naming line 3, got %v", err)
	}
}
