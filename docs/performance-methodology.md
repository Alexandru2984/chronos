# Performance methodology

Performance is worth 5 points. Its purpose is to detect implementations that are unusable under
modest load, not to rank small differences.

## Workload

`performance/workload.v1.json` is frozen and identical for every participant:

| Stage | Procedure |
|---|---|
| Simulation throughput | 3 jobs of 1000 ticks with 5 factions, each on a new universe, from submission to completion |
| Snapshot, fork, comparison | Sequential requests on that history: 60, 10 and 10 samples in each of 3 repetitions |
| Export and import | 3 repetitions of 3 cycles for a universe with 100 ticks |
| Reads | 3 windows of 10 s after 3 s of warm-up, 4 closed-loop clients, 3 endpoints in rotation |
| Resources | `docker stats` every 2 s during the simulation and read stages, without the database |
| Startup | Time from an authorized restart until `/readyz` succeeds |

Concurrency is limited to 8 by the workload schema. The complete stage takes about one minute with
a fast target.

## Statistics

Percentiles use the nearest-rank method within a repetition. The reported value is the median of
the repetitions, together with minimum, maximum, sample standard deviation and coefficient of
variation. All repetitions remain in the report. `band_stable: false` marks a check whose
repetitions fall into different scoring bands; treat such a result with caution.

A metric that cannot be measured has the value `null` and a reason. It is never estimated.

If the target answers reads with HTTP 429, the read metrics are `blocked`: rate limiting is a
legitimate protection, but the result is not comparable. The operator may document how to disable
it for all participants, or a reviewer decides.

## Conditions

- Participants are measured one at a time, on the same host and with the mandated container limits.
  Stop the other participants' deployments first.
- Performance runs before the other suites on a newly created database.
- If the 1-minute load exceeds 0.6 per CPU at the start, nothing is measured and the checks are
  `blocked`. A rise during the measurement is reported as a warning.
- The client runs on the same host. `health_latency_p50_ms` reports the floor of client, loopback
  and proxy, which puts small latencies in context.

## Interpretation

The host is shared, so results are comparable only between participants measured in similar
conditions. Bands are deliberately wide. The numbers measured with the synthetic target verify the
machinery and say nothing about any participant.
