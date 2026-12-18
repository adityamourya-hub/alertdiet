//go:build js && wasm

// Command wasm runs alertdiet in a web browser. Nothing leaves the page.
package main

import (
	"bytes"
	"fmt"
	"strings"
	"syscall/js"

	"github.com/adityamourya-hub/alertdiet/internal/acks"
	"github.com/adityamourya-hub/alertdiet/internal/analyze"
	"github.com/adityamourya-hub/alertdiet/internal/history"
	"github.com/adityamourya-hub/alertdiet/internal/render"
	"github.com/adityamourya-hub/alertdiet/internal/sim"
)

func list(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// analyse takes an options object and returns {text, markdown} or {error}.
func analyse(o js.Value) (res map[string]any) {
	defer func() {
		if p := recover(); p != nil {
			res = map[string]any{"error": fmt.Sprint("unexpected problem: ", p)}
		}
	}()
	fail := func(err error) map[string]any { return map[string]any{"error": err.Error()} }
	cfg := analyze.Default()
	if s := o.Get("scope").String(); s != "" {
		cfg.Scope = list(s)
	}
	cfg.Ignore = list(o.Get("ignore").String())
	cfg.Short = int64(o.Get("shortMin").Int()) * 60
	cfg.FlapGap = int64(o.Get("flapMin").Int()) * 60
	cfg.MinFirings = max(1, o.Get("minFirings").Int())
	if cfg.Short < 60 || cfg.FlapGap < 60 {
		return fail(fmt.Errorf("the blip and flapping times must be at least 1 minute"))
	}

	var resp *history.Response
	var rules map[string][]history.Rule
	var w history.Window
	var err error
	if h := o.Get("history").String(); h == "" {
		resp, w, _ = sim.Generate(1, 30)
		rules = sim.Rules()
	} else {
		if resp, err = history.Read(strings.NewReader(h)); err != nil {
			return fail(fmt.Errorf("this doesn't look like an alert history file; check you didn't swap the two files (%w)", err))
		}
		if r := o.Get("rules").String(); r != "" {
			if rules, err = history.ReadRules(strings.NewReader(r)); err != nil {
				return fail(fmt.Errorf("rules file: %w", err))
			}
		}
	}
	eps, w, err := history.Episodes(resp, w)
	if err != nil {
		return fail(err)
	}
	if len(eps) == 0 {
		return fail(fmt.Errorf("no firing alerts found in this history"))
	}
	var warning string
	if v := o.Get("acks"); v.Type() == js.TypeString && v.String() != "" {
		responses, err := acks.Read(strings.NewReader(v.String()))
		if err != nil {
			return fail(fmt.Errorf("responses file: %w", err))
		}
		if analyze.MarkActed(eps, responses, cfg.JoinWindow) == 0 {
			warning = "No responses matched a firing. Check the alert names and times, and that they use the same time zone as the history."
		}
	}
	rep := analyze.Run(eps, w, cfg)
	rep.Locate(rules)
	var text, md bytes.Buffer
	render.Text(&text, rep, 50)
	render.Markdown(&md, rep, 50)
	return map[string]any{"text": text.String(), "markdown": md.String(), "warning": warning}
}

func main() {
	js.Global().Set("alertdiet", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) != 1 {
			return map[string]any{"error": "expected one options object"}
		}
		return analyse(args[0])
	}))
	select {}
}
