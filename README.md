# alertdiet

**Find the Prometheus alerts that wake people up for nothing, and get the exact change to fix each one.**

[![test](https://github.com/adityamourya-hub/alertdiet/actions/workflows/test.yml/badge.svg)](https://github.com/adityamourya-hub/alertdiet/actions/workflows/test.yml)
[![MIT licence](https://img.shields.io/badge/licence-MIT-blue.svg)](LICENSE)

![Terminal output of the alertdiet demo, listing three noisy alert rules with the problem, fix and cost of each](docs/demo.svg)

Most noisy alerts come from a handful of rules. Everyone on call knows which ones they are, but nobody has the numbers, so they never get fixed.

alertdiet reads the alert history Prometheus already has and gives you those numbers, along with a fix for each rule and what that fix will cost you.

## Quick start

You need [Go](https://go.dev/dl/) 1.22 or newer.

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

Every report also tries its fixes on the newest 30% of your history, so you can see whether they hold up. Check with the team that owns a rule before you change it, since alertdiet can't see which alerts someone acted on.

## Options

| Option | What it does |
|---|---|
| `-days 14` | How much history to read (default 30) |
| `-file history.json` | Read a saved `query_range` response for `ALERTS{alertstate="firing"}` |
| `-scope node,service` | Labels that show two alerts are about the same thing |
| `-step 30s` | How often to sample (default 1 minute) |
| `-top 20` | How many rules to show |
| `-json` | Output for scripts |

Set `PROMETHEUS_TOKEN` if your server needs a bearer token.

## Contributing

This is an early version, tested on simulated alerts so far. If you run it on real ones, [open an issue](https://github.com/adityamourya-hub/alertdiet/issues/new) and say what it got right or wrong.

To work on the code:

```bash
git clone https://github.com/adityamourya-hub/alertdiet
cd alertdiet
go test ./...
```

## Developer

Built by **Aditya Mourya**: [GitHub](https://github.com/adityamourya-hub) · [X](https://x.com/AdityaMouryax)

If alertdiet saves you a 3 a.m. page, give it a star.

## Licence

[MIT](LICENSE)
