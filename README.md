# alertdiet

**Find the Prometheus alerts that wake people up for nothing, and get the exact change to fix each one.**

[![test](https://github.com/adityamourya-hub/alertdiet/actions/workflows/test.yml/badge.svg)](https://github.com/adityamourya-hub/alertdiet/actions/workflows/test.yml)
[![MIT licence](https://img.shields.io/badge/licence-MIT-blue.svg)](LICENSE)

![Terminal output of the alertdiet demo, listing three noisy alert rules with the problem, fix and cost of each](docs/demo.svg)

*This is the built-in demo, which uses fake data.*

Most noisy alerts come from a handful of rules. Everyone on call knows which ones they are, but nobody has the numbers, so they never get fixed.

alertdiet gets you the numbers. It reads the alert history Prometheus already has and shows which rules are noisy, why, what to change, and what that change will cost you.

## Try it in 30 seconds

You need [Go](https://go.dev/dl/) 1.22 or newer. You don't need a Prometheus server for the demo.

```bash
go run github.com/adityamourya-hub/alertdiet@latest demo
```

## Run it on your own alerts

```bash
go install github.com/adityamourya-hub/alertdiet@latest
alertdiet report -url http://localhost:9090
```

It's one command that only reads data. There's no agent, database or account, and it never edits your rules.

<details>
<summary>Tokens, saved files and other options</summary>

- **Login:** set `PROMETHEUS_TOKEN` if your server needs a bearer token.
- **No direct access:** save a `query_range` response for `ALERTS{alertstate="firing"}`, then run `alertdiet report -file history.json`.
- **History:** Prometheus keeps 15 days by default, so you may get less than the 30 days alertdiet asks for.

| Option | What it does |
|---|---|
| `-days 14` | How much history to read |
| `-scope node,service` | Labels that show two alerts are about the same thing |
| `-step 30s` | How often to sample. Shorter firings can be missed |
| `-top 20` | How many rules to show |
| `-json` | Output for scripts |

</details>

## What it catches

| If an alert... | alertdiet suggests... |
|---|---|
| clears by itself within 10 minutes | a longer `for:` |
| keeps clearing and coming back | `keep_firing_for:` |
| only fires because something bigger broke | an Alertmanager inhibit rule, ready to paste |
| has been on for days | fixing the cause or deleting the rule |

## Why trust the suggestions?

You shouldn't, until you've checked them. alertdiet tries to make that easy:

- **It tests itself on your data.** It learns fixes from the older 70% of your history, then tries them on the newest 30%. If the two results are far apart, be suspicious.
- **It shows the downside.** Waiting 5 more minutes means real alerts arrive 5 minutes later, and the report says so.
- **It flags critical rules**, so you look at past incidents before changing them.
- **It stays quiet without evidence.** Rules with fewer than 10 firings are skipped, unless they stay on for days.

## What it can't do

- **It doesn't know if an alert mattered.** It sees when alerts fired, not whether someone acted. Talk to the team that owns a rule before changing it.
- **It counts alerts, not pages.** Alertmanager may already be grouping or silencing some of them.
- **It's new.** So far it has been tested on simulated alerts only, so don't read the demo numbers as a promise.

## Help make it better

The most useful thing you can do is run it on real alerts and [tell me what it got wrong](https://github.com/adityamourya-hub/alertdiet/issues/new). Please remove private names first.

Code is welcome too. It's a small Go project with no outside libraries, and `go test ./...` runs everything. The decisions are made in [`internal/analyze/analyze.go`](internal/analyze/analyze.go).

If it helps you silence an alert, a star helps other on-call people find it.

## Licence

[MIT](LICENSE)
