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
	"strings"
	"time"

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

Set PROMETHEUS_TOKEN if your Prometheus needs a bearer token.
Run "alertdiet report -h" for all options.
`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "alertdiet:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(out, usage)
		return nil
	}
	cmd := args[0]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	cfg := analyze.Default()
	days := fs.Int("days", 30, "days of history")
	seed := fs.Int64("seed", 1, "seed for fake data")
	url := fs.String("url", "", "Prometheus base URL")
	file := fs.String("file", "", "saved query_range response, or - for stdin")
	step := fs.Duration("step", time.Minute, "sampling step for -url; shorter firings can be missed")
	scope := fs.String("scope", strings.Join(cfg.Scope, ","), "labels that tie alerts to the same thing")
	top := fs.Int("top", 10, "rules to show")
	asJSON := fs.Bool("json", false, "print JSON")
	switch cmd {
	case "demo", "report", "simulate":
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return nil
	default:
		return fmt.Errorf("unknown command %q; run alertdiet help", cmd)
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *days < 1 {
		return errors.New("-days must be at least 1")
	}
	if *step < time.Second {
		return errors.New("-step must be at least 1s")
	}
	cfg.Scope = strings.Split(strings.ReplaceAll(*scope, " ", ""), ",")

	var resp *history.Response
	var w history.Window
	var err error
	switch {
	case cmd == "simulate":
		resp, _, _ = sim.Generate(*seed, *days)
		return json.NewEncoder(out).Encode(resp)
	case cmd == "demo":
		resp, w, _ = sim.Generate(*seed, *days)
		if !*asJSON {
			fmt.Fprint(out, "DEMO: this is fake data\n\n")
		}
	case (*url == "") == (*file == ""):
		return errors.New("give either -url or -file")
	case *url != "":
		end := time.Now().Unix()
		w = history.Window{Start: end - int64(*days)*86400, End: end, Step: int64(step.Seconds())}
		resp, err = history.Fetch(&http.Client{Timeout: 2 * time.Minute}, *url, os.Getenv("PROMETHEUS_TOKEN"), w)
	case *file == "-":
		resp, err = history.Read(os.Stdin)
	default:
		var f *os.File
		if f, err = os.Open(*file); err == nil {
			defer f.Close()
			resp, err = history.Read(f)
		}
	}
	if err != nil {
		return err
	}
	eps, w, err := history.Episodes(resp, w)
	if err != nil {
		return err
	}
	if len(eps) == 0 {
		return errors.New("no firing alerts found in this history")
	}
	rep := analyze.Run(eps, w, cfg)
	if *asJSON {
		e := json.NewEncoder(out)
		e.SetIndent("", "  ")
		return e.Encode(rep)
	}
	render.Text(out, rep, *top)
	return nil
}
