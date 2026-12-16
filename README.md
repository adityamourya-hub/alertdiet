# alertdiet

Finds your noisiest Prometheus alerts and tells you how to fix them.

It reads the alert history Prometheus already stores, so there is nothing to install on your servers. It only reads data and never changes your rules.

## Try it

Needs Go 1.22 or newer.

```bash
git clone https://github.com/adityamourya-hub/alertdiet
cd alertdiet
go run . demo
```

Output from the fake demo data, shortened:

```
1437 alerts in 30 days, from 7 rules, look like 989 separate incidents
The fixes below would remove 1236 of them (86%)

1. HighCPU: 898 alerts, 800 removable
   Problem: 94% of firings cleared by themselves within 10 minutes
   Fix:     in the Prometheus rule, add 5m to the current `for:` value
   Cost:    the other 98 alerts would arrive 5m later
```

## Use it on your own alerts

```bash
go build .
./alertdiet report -url http://localhost:9090 -days 30
```

Set `PROMETHEUS_TOKEN` if your server needs a bearer token. Prometheus keeps 15 days by default, so you may have less history than you ask for.

No direct access? Save a `query_range` response for `ALERTS{alertstate="firing"}` and run `./alertdiet report -file history.json`.

| Option | Meaning |
|---|---|
| `-scope node,service` | Labels that show two alerts are about the same thing |
| `-step 30s` | How often to sample. Firings shorter than this can be missed |
| `-top 20` | How many rules to show |
| `-json` | Output for scripts |

## What it looks for

| Problem | Suggested fix |
|---|---|
| Clears by itself within 10 minutes | A longer `for:` |
| Keeps coming back soon after clearing | `keep_firing_for:` |
| Fires while another alert explains it | An Alertmanager inhibit rule |
| Stays on for days | Fix the cause or delete the rule |

Rules with fewer than 10 firings are skipped, except ones that stay on for days.

Each report also learns fixes from the older 70% of your history and tests them on the newest 30%. If the two percentages are far apart, don't trust the suggestions yet.

## Limits

- **It can't tell whether an alert mattered.** It sees when alerts fired, not whether someone acted. A short alert can still be a real problem, so review each fix with the team that owns the rule.
- **It counts firing alerts, not messages sent.** Alertmanager may already group or silence some of them.
- **It has only been tested on simulated alerts so far.** The fake data contains the problems the tool looks for, so the demo numbers say nothing about your results.

If you try it on real alerts, please open an issue saying which suggestions were right or wrong. Remove private names first.

## Development

```bash
go test ./...
```

No outside libraries are used. Licensed under MIT.
