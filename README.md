# alertdiet

**Find the Prometheus alerts that wake people up for nothing, and get the exact change to fix each one.**

[![test](https://github.com/adityamourya-hub/alertdiet/actions/workflows/test.yml/badge.svg)](https://github.com/adityamourya-hub/alertdiet/actions/workflows/test.yml)
[![MIT licence](https://img.shields.io/badge/licence-MIT-blue.svg)](LICENSE)

**[Try it in your browser →](https://adityamourya-hub.github.io/alertdiet/)** Nothing to install, and your files never leave your machine.

![Terminal output of the alertdiet demo, listing three noisy alert rules with the problem, fix and cost of each](docs/demo.svg)

Most noisy alerts come from a handful of rules. Everyone on call knows which ones they are, but nobody has the numbers, so they never get fixed.

alertdiet reads the alert history Prometheus already has and gives you those numbers, along with a fix for each rule and what that fix will cost you.

## Quick start

You need [Go](https://go.dev/dl/) 1.22 or newer. On a Mac, use the latest version.

```bash
go install github.com/adityamourya-hub/alertdiet@latest

alertdiet demo                                # try it on sample data
alertdiet report -url http://localhost:9090   # run it on your Prometheus
```

It only reads data and never edits your rules.

## Fixes it suggests

| Your alert... | Suggested fix |
|---|---|
| clears by itself within 10 minutes | a longer `for:` |
| keeps clearing and coming back | `keep_firing_for:` |
| only fires because something bigger broke | an Alertmanager inhibit rule, ready to paste |
| has been on for days | fix the cause or delete the rule |

Every report also tries its fixes on the newest 30% of your history, so you can see whether they hold up. Check with the team that owns a rule before you change it. By default alertdiet can't see who acted on an alert, so give it a responses file (below) if you have one. A firing someone acknowledged or snoozed is then never removed, and a fix that would delay one is refused.

## Common setups

**Thanos, Mimir or a server behind a login**

```bash
export PROMETHEUS_TOKEN=...
alertdiet report -url https://mimir.example.com/prometheus -header "X-Scope-OrgID: my-team"
```

**One team's alerts, as Markdown for an issue or wiki**

```bash
alertdiet report -url http://localhost:9090 -match 'team="payments"' -format markdown > report.md
```

**A weekly check in CI** that fails when more than 40% of alerts are removable

```bash
alertdiet report -url "$PROMETHEUS_URL" -fail-above 40
```

**No direct access to Prometheus:** ask someone to save these two API responses.

```bash
curl -G http://localhost:9090/api/v1/query_range \
  --data-urlencode 'query=ALERTS{alertstate="firing"}' \
  -d start=2026-12-10T00:00:00Z -d end=2026-12-16T00:00:00Z -d step=60 > history.json
curl http://localhost:9090/api/v1/rules > rules.json

alertdiet report -file history.json -rules rules.json
```

**Include who responded:** export acknowledgements and snoozes from your paging tool to a CSV with an `alert` column and a `time` column (RFC 3339 or Unix seconds). Extra columns such as `node` narrow the match, and an empty cell matches any value.

```csv
alert,time,node
HighCPU,2026-12-14T09:12:00Z,web-3
HighCPU,2026-12-15T16:40:00Z,
```

```bash
alertdiet report -file history.json -rules rules.json -acks responses.csv
```

**Docker**

```bash
docker build -t alertdiet https://github.com/adityamourya-hub/alertdiet.git
docker run --rm alertdiet demo
```

## Options

| Option | What it does |
|---|---|
| `-days 14` | How much history to read (default 30) |
| `-format markdown` | `text`, `markdown` or `json` |
| `-match 'team="web"'` | Only alerts with these labels |
| `-ignore Watchdog,Info` | Leave these alerts out |
| `-scope node,service` | Labels that show two alerts are about the same thing |
| `-short 5m` | How quickly an alert must clear to count as a blip (default 10m) |
| `-flap 30m` | How soon an alert must return to count as flapping (default 15m) |
| `-min-firings 20` | Skip rules with fewer firings (default 10) |
| `-step 30s` | How often to sample (default 1m) |
| `-top 20` | How many rules to show |
| `-fail-above 40` | Exit with code 2 above this percent of removable alerts |
| `-acks responses.csv` | Acknowledgements and snoozes; those firings are never removed (see Include who responded) |

Run `alertdiet report -h` for the full list. Exit codes are 0 for success, 1 for an error and 2 when `-fail-above` is exceeded.

## Contributing

This is an early version, tested on simulated alerts so far. If you run it on real ones, [open an issue](https://github.com/adityamourya-hub/alertdiet/issues/new/choose) and say what it got right or wrong.

Want to work on the code? [CONTRIBUTING.md](CONTRIBUTING.md) covers the setup, where things are, and how to add a new kind of fix. The project has no outside libraries.

## Developer

Built by **Aditya Mourya**: [GitHub](https://github.com/adityamourya-hub) · [X](https://x.com/AdityaMouryax)

If alertdiet saves you a 3 a.m. page, give it a star.

## Licence

[MIT](LICENSE)
