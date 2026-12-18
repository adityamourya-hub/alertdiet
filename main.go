// Command alertdiet reports which Prometheus alert rules are noisy and how to fix them.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/adityamourya-hub/alertdiet/internal/acks"
	"github.com/adityamourya-hub/alertdiet/internal/analyze"
	"github.com/adityamourya-hub/alertdiet/internal/history"
	"github.com/adityamourya-hub/alertdiet/internal/render"
	"github.com/adityamourya-hub/alertdiet/internal/sim"
)

const usage = `alertdiet finds noisy Prometheus alerts and suggests how to fix them.

  alertdiet demo                                 try it on fake data
  alertdiet report -url http://localhost:9090    read from Prometheus (read-only)
  alertdiet report -file history.json            read a saved query_range response
  alertdiet simulate > history.json              write fake data to a file
  alertdiet version                              print the version

Run "alertdiet report -h" for all options.

Exit codes: 0 ok, 1 error, 2 noise is above -fail-above.
`

// version is set by release builds.
var version = ""

var errNoisy = errors.New("too noisy")

func main() {
	err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	switch {
	case err == nil || errors.Is(err, flag.ErrHelp):
	case errors.Is(err, errNoisy):
		fmt.Fprintln(os.Stderr, "alertdiet:", err)
		os.Exit(2)
	default:
		fmt.Fprintln(os.Stderr, "alertdiet:", err)
		os.Exit(1)
	}
}

// headers collects repeated -header flags.
type headers struct{ h http.Header }

func (h headers) String() string { return "" }
func (h headers) Set(s string) error {
	k, v, ok := strings.Cut(s, ":")
	if !ok || strings.TrimSpace(k) == "" {
		return errors.New(`want "Name: value"`)
	}
	h.h.Add(strings.TrimSpace(k), strings.TrimSpace(v))
	return nil
}

func list(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func run(args []string, in io.Reader, out, errOut io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(out, usage)
		return nil
	}
	cmd := args[0]
	switch cmd {
	case "demo", "report", "simulate":
	case "version", "-version", "--version":
		fmt.Fprintln(out, "alertdiet", buildVersion())
		return nil
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return nil
	default:
		return fmt.Errorf("unknown command %q; run alertdiet help", cmd)
	}

	cfg := analyze.Default()
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(errOut)
	days := fs.Int("days", 30, "days of history")
	format := fs.String("format", "text", "text, markdown or json")
	asJSON := fs.Bool("json", false, "same as -format json")
	top := fs.Int("top", 10, "rules to show in text and markdown")
	scope := fs.String("scope", strings.Join(cfg.Scope, ","), "labels that tie alerts to the same thing")
	ignore := fs.String("ignore", "", "alert names to leave out, separated by commas")
	short := fs.Duration("short", 10*time.Minute, "a firing this short cleared by itself")
	flap := fs.Duration("flap", 15*time.Minute, "firing again within this gap is flapping")
	minFirings := fs.Int("min-firings", cfg.MinFirings, "skip rules with fewer firings than this")
	failAbove := fs.Float64("fail-above", 0, "exit with code 2 if more than this percent of alerts is removable")
	var seed *int64
	if cmd != "report" {
		seed = fs.Int64("seed", 1, "seed for fake data")
	}
	var url, file, rulesFile, match, acksFile *string
	var step, timeout *time.Duration
	hdr := headers{http.Header{}}
	if cmd == "report" {
		url = fs.String("url", os.Getenv("PROMETHEUS_URL"), "Prometheus base URL, or set PROMETHEUS_URL")
		file = fs.String("file", "", "saved query_range response, or - for stdin")
		rulesFile = fs.String("rules", "", "saved /api/v1/rules response, to show exact new values with -file")
		match = fs.String("match", "", `extra label matchers for -url, such as team="web"`)
		acksFile = fs.String("acks", "", "CSV of acknowledgements and snoozes (alert,time[,label]); firings people responded to are never removed")
		step = fs.Duration("step", time.Minute, "sampling step for -url; shorter firings can be missed")
		timeout = fs.Duration("timeout", 2*time.Minute, "time limit for each request")
		fs.Var(hdr, "header", `extra request header "Name: value"; can be repeated`)
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if *asJSON {
		*format = "json"
	}
	switch {
	case *format != "text" && *format != "markdown" && *format != "json":
		return fmt.Errorf("unknown -format %q; use text, markdown or json", *format)
	case *days < 1:
		return errors.New("-days must be at least 1")
	case *top < 1:
		return errors.New("-top must be at least 1")
	case *short < time.Minute || *flap < time.Minute:
		return errors.New("-short and -flap must be at least 1m")
	case step != nil && *step < time.Second:
		return errors.New("-step must be at least 1s")
	}
	cfg.Scope, cfg.Ignore = list(*scope), list(*ignore)
	cfg.Short, cfg.FlapGap = int64(short.Seconds()), int64(flap.Seconds())
	cfg.MinFirings = max(1, *minFirings)

	var resp *history.Response
	var rules map[string][]history.Rule
	var w history.Window
	var err error
	switch cmd {
	case "simulate":
		resp, _, _ = sim.Generate(*seed, *days)
		return json.NewEncoder(out).Encode(resp)
	case "demo":
		resp, w, _ = sim.Generate(*seed, *days)
		rules = sim.Rules()
		if *format != "json" {
			fmt.Fprint(out, "DEMO: this is fake data\n\n")
		}
	default:
		if *file != "" {
			resp, err = open(*file, in, history.Read)
			break
		}
		if *url == "" {
			return errors.New("give -url or -file")
		}
		if t := os.Getenv("PROMETHEUS_TOKEN"); t != "" && hdr.h.Get("Authorization") == "" {
			hdr.h.Set("Authorization", "Bearer "+t)
		}
		c := &history.Client{HTTP: &http.Client{Timeout: *timeout}, Base: *url, Header: hdr.h}
		end := time.Now().Unix()
		w = history.Window{Start: end - int64(*days)*86400, End: end, Step: int64(step.Seconds())}
		if resp, err = c.Fetch(*match, w); err == nil && *rulesFile == "" {
			var e error
			if rules, e = c.FetchRules(); e != nil {
				fmt.Fprintln(errOut, "alertdiet: could not read current rules, so exact values are not shown:", e)
			}
		}
	}
	if err != nil {
		return err
	}
	if rulesFile != nil && *rulesFile != "" {
		if rules, err = open(*rulesFile, in, history.ReadRules); err != nil {
			return err
		}
	}
	eps, w, err := history.Episodes(resp, w)
	if err != nil {
		return err
	}
	if len(eps) == 0 {
		return errors.New("no firing alerts found in this history")
	}
	if acksFile != nil && *acksFile != "" {
		responses, err := open(*acksFile, in, acks.Read)
		if err != nil {
			return err
		}
		if analyze.MarkActed(eps, responses, cfg.JoinWindow) == 0 {
			fmt.Fprintln(errOut, "alertdiet: no acknowledgements matched a firing; check the alert names and times in the acks file, and that they are in the same time zone as the history")
		}
	}
	rep := analyze.Run(eps, w, cfg)
	rep.Locate(rules)
	switch *format {
	case "json":
		e := json.NewEncoder(out)
		e.SetIndent("", "  ")
		err = e.Encode(rep)
	case "markdown":
		render.Markdown(out, rep, *top)
	default:
		render.Text(out, rep, *top)
	}
	if err == nil && *failAbove > 0 && rep.Noise()*100 > *failAbove {
		return fmt.Errorf("%w: %.0f%% of alerts are removable, the limit is %g%%", errNoisy, rep.Noise()*100, *failAbove)
	}
	return err
}

func open[T any](path string, in io.Reader, read func(io.Reader) (T, error)) (T, error) {
	if path == "-" {
		return read(in)
	}
	f, err := os.Open(path)
	if err != nil {
		var zero T
		return zero, err
	}
	defer f.Close()
	return read(f)
}

func buildVersion() string {
	if version != "" {
		return version
	}
	if i, ok := debug.ReadBuildInfo(); ok && i.Main.Version != "" {
		return i.Main.Version
	}
	return "(devel)"
}
