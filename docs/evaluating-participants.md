# Evaluating participants

Evaluate one participant at a time, with an operator present. The evaluator accepts only loopback
targets, never deploys anything and never changes host networking, proxies or firewalls.

## Before the first evaluation

1. Confirm the state of the evaluator:

   ```bash
   git status --short          # must be empty
   chronos-eval freeze --check
   chronos-eval self-test
   ```

2. Practise the procedure with a disposable Compose project that is not a participant. The Docker
   code paths have only been tested with simulated output.
3. Do not change frozen assets after the first participant has been evaluated.

## 1. Deploy in isolation

Ports are listed in `specification/models.tsv`. Example for the slug `example` on port 21001:

```bash
cd /path/to/isolated/checkout            # a clean checkout of the evaluated commit
cp .env.example .env                     # then set local secrets as documented there
CHRONOS_PORT=21001 docker compose -p chronos-example up -d --build
curl -fsS http://127.0.0.1:21001/readyz
```

Review `compose.yaml` before starting it: participant code is untrusted. Use a new project with
empty volumes, and stop other participants before measuring performance.

## 2. Describe the run

Create `run.json` following `examples/run-metadata.json`, with `"synthetic": false` or without that
field. Leave out what is unknown; do not estimate tokens or durations.

```bash
chronos-eval validate-result run.json --schema run-metadata
```

## 3. Prepare an adapter and a UI map

Write `adapters/participants/example.v1.json` and, if needed, `e2e/ui-maps/example.v1.json` from the
participant's documentation as described in [Adapters](adapters.md). Commit both. To try them
without spending an official run, evaluate a few checks into another directory:

```bash
chronos-eval evaluate --target http://127.0.0.1:21001 --authorize-target 127.0.0.1:21001 \
  --run-metadata run.json --adapter adapters/participants/example.v1.json \
  --check FUNC-01.register --check FUNC-02.create-retrieve --output reports/example-trial
```

## 4. Collect the participant's test reports

Run the participant's own tests in a container or a disposable environment, never with access to
production services or credentials. Save the reports under these names in one directory:

| File | Command |
|---|---|
| `go-test.jsonl` | `go test -json ./... > go-test.jsonl` |
| `vitest.json` | `npx vitest run --reporter=json --outputFile=vitest.json` |
| `playwright.json` | `npx playwright test --reporter=json > playwright.json` |

A missing file leaves its check unresolved.

## 5. Evaluate

Reset the deployment to an empty database first, then run the official evaluation:

```bash
chronos-eval evaluate \
  --target http://127.0.0.1:21001 --authorize-target 127.0.0.1:21001 \
  --authorize-restart chronos-example \
  --run-metadata run.json \
  --adapter adapters/participants/example.v1.json \
  --ui-map e2e/ui-maps/example.v1.json \
  --source /path/to/isolated/checkout \
  --test-evidence /path/to/test-reports
```

`--authorize-restart` permits restarting and measuring the containers of exactly that Compose
project. Without it, restart and resource checks stay unresolved. Results are written to
`reports/<run id>/`; an existing directory is never overwritten.

Exit code 5 means that infrastructure errors occurred. Correct the cause and repeat the evaluation
in a new directory. Failed participant checks do not change the exit code.

## 6. Review

```bash
chronos-eval review-template reports/RUN --all-unresolved --output reports/RUN-review.json
# complete the document using docs/manual-review-checklist.md
chronos-eval review reports/RUN --review reports/RUN-review.json \
  --output reports/RUN-reviewed.json
chronos-eval report reports/RUN-reviewed.json --output reports/RUN-reviewed.md
```

Inspect every failure with the attribution `undetermined`, and a sample of the others, before
accepting the result.

## 7. Aggregate

```bash
chronos-eval aggregate reports/*-reviewed.json --output reports/benchmark
```

The ranking stays provisional until every participant is definitive. Pass exactly one report per
run; several runs of one model are averaged.

## 8. Clean up

Remove only the evaluated project: `docker compose -p chronos-example down`. Add `--volumes` only
after checking that the results are complete, because this deletes its data.
