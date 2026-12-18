# Contributing

Thanks for helping. The most useful contribution is a report from real alerts, saying which suggestions were right or wrong.

## Set up

You need Go 1.22 or newer. On a Mac, use the latest version. There is nothing else to install.

```bash
git clone https://github.com/adityamourya-hub/alertdiet
cd alertdiet
make test
make demo
```

## Where things are

| Path | What it does |
|---|---|
| `main.go` | Commands and options |
| `internal/history` | Reads Prometheus data and turns samples into firings |
| `internal/analyze` | Groups incidents, finds noisy rules and picks fixes |
| `internal/render` | Text and Markdown output |
| `internal/sim` | Fake alert history for the demo and tests |
| `web` | The browser version, published to GitHub Pages |

## Running the browser version

```bash
GOOS=js GOARCH=wasm go build -o web/alertdiet.wasm ./web/wasm
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/
cd web && python3 -m http.server 8000
```

Then open http://localhost:8000.

## Adding a new kind of fix

1. Add the problem to the fake history in `internal/sim`.
2. Add it to `TestFindsPlantedProblems` and watch the test fail.
3. Detect it in `internal/analyze`, and teach `removedBy` what the fix removes.
4. Explain it in `internal/render`, including what the fix costs.

Healthy rules in the fake history must stay out of the report.

## Pull requests

Keep each one to a single change, with a test. Please open an issue first for anything large or for a new dependency, since the project has none today.
