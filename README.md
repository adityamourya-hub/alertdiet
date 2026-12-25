# alertdiet

Reads the firing history that Prometheus keeps in the `ALERTS` series, finds rules whose alerts mostly resolve, flap or duplicate another alert, and prints one configuration change per rule with an estimate of the firings it would have removed. It is a single Go binary with no third-party dependencies. It only reads data and does not modify rules.

Status: early. It has been tested on generated alert history, not on production data.

![Demo output](docs/demo.svg)

## Usage

Go 1.22 or newer.

    go install github.com/adityamourya-hub/alertdiet@latest
    alertdiet demo                                  # generated history
    alertdiet report -url http://localhost:9090

Offline, from two saved API responses:

    curl -G http://localhost:9090/api/v1/query_range \
      --data-urlencode 'query=ALERTS{alertstate="firing"}' \
      -d start=2026-12-10T00:00:00Z -d end=2026-12-16T00:00:00Z -d step=60 > history.json
    curl http://localhost:9090/api/v1/rules > rules.json
    alertdiet report -file history.json -rules rules.json

Behind authentication, with Thanos or Mimir:

    export PROMETHEUS_TOKEN=...
    alertdiet report -url https://mimir.example.com/prometheus -header "X-Scope-OrgID: team"

A build that runs entirely in the browser is published at <https://adityamourya-hub.github.io/alertdiet/>.

## Analysis

Samples are joined into firings per series. For each rule with at least 10 firings, the tool considers three changes and keeps the one that removes the most:

| Change | Evidence required | Value |
|---|---|---|
| Lengthen `for` | At least 50% of firings clear within 10 minutes | 90th percentile of those durations |
| Set `keep_firing_for` | At least 50% return within 15 minutes of clearing | 90th percentile of those gaps |
| Alertmanager inhibit rule | A less frequent alert with the same scope label covers at least 80% of firings, and at least three times what its active time would explain by chance | The covering alert and label |

A rule whose firings mostly last a day or longer is reported as stale, with no automatic change. Two rules are never set to inhibit each other.

As a check, changes are also derived from the first 70% of the period and applied to the rest. The report shows predicted and actual removal.

If a responses file is supplied, any firing that a person acknowledged or snoozed is kept, and a change that would delay or hide one is refused:

    alertdiet report -file history.json -rules rules.json -acks responses.csv

The file is CSV with `alert` and `time` columns. Other columns are matched against labels.

## Options

| Option | Default | |
|---|---|---|
| `-days` | 30 | History to read |
| `-step` | 1m | Sampling step |
| `-format` | text | `text`, `markdown` or `json` |
| `-match` | | Extra label matchers for the query |
| `-ignore` | | Rules to leave out |
| `-scope` | node,instance,pod,service | Labels that identify the same object |
| `-short`, `-flap` | 10m, 15m | Thresholds in the table above |
| `-min-firings` | 10 | Minimum evidence per rule |
| `-fail-above` | 0 (off) | Exit with status 2 above this percentage of removable firings |

`alertdiet report -h` lists the rest. Exit status is 0 on success and 1 on error.

## Limitations

- Removal counts are firings, not notifications. Alertmanager grouping, routing and silences are not modelled.
- Firings shorter than the sampling step are missed, and all durations are rounded to it.
- Without a responses file, the tool cannot tell whether a short alert mattered. A longer `for` also delays every true alert by the same amount. Rules with severity `critical` or `page` are marked and should be reviewed by their owners.
- Inhibition is inferred from co-occurrence, which does not establish cause.
- If an alert name is defined in more than one place, the current value and file are not reported.

## Development

    make test       # gofmt, go vet, go test
    make build

History parsing is in `internal/history`, the rules above in `internal/analyze` and output in `internal/render`. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT. See [LICENSE](LICENSE).
