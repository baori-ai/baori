---
id: "TD-01MABTKX1CAWYNVVV0J6JG6VE0"
title: "Older checks and release jobs may run longer than 8 minutes"
kind: "debt"
severity: "low"
status: "open"
files:
  - ".github/workflows/checks.yml"
  - ".github/workflows/npm-release.yml"
found_in:
  change: "01MABJ7D9PDBRCZ313HMTZZXD8"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "d486dc60-e860-4670-bd9e-b315c13e8353"
created_at: "2026-12-21T08:13:47.309Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

Every job that change 01MABJ7D9PDBRCZ313HMTZZXD8 adds stops after 8 minutes. The older jobs of `.github/workflows/checks.yml` and `npm-release.yml` may run longer: framework, view and go-race have limits of 30 minutes, the tooling shards of 25, and dockerproofs of 60.

## Fix

Measure each job on a few green runs of main, split the slow ones into shards and set each limit to 8 minutes where that is possible.

## Measured on 30 December 2026

In CI run 52699526619 these jobs were over 8 minutes: view 16, dockerproofs rest 2/2 15.7, framework 13.3, tooling 3/8 10.2, tooling 2/8 9.5, dockerproofs rest 1/2 9.2 and tooling 5/8 8.5. The view job ran its suite twice, since Node could not read one coverage file. Now tooling has 10 shards, the rest round of the Docker proofs 6, framework 3 and view 2, all dealt by those measured seconds, and `cmd/guard` is dealt in two parts. The new times are an estimate until a CI run shows them. The limits in the workflow stay as they are until then.

## Measured on 31 December 2026

In CI run 53001631313, green in every job, seven jobs were still over 8 minutes: tooling 10/10 10.3, 2/10 8.7 and 8/10 8.6, and the rest round of the Docker proofs 6/6 9.2, 5/6 9.2, 4/6 8.7 and 3/6 8.6. The longest of all others was go-race 2/2 with 7.6. The seconds of that run are now in `scripts/checks/weights.json`, with what each job needs before its first test. Tooling has 13 shards, the rest round 11, framework 4, go-race 3 and view 2, and `cmd/guard` is dealt in three parts. `test/checks-shards.test.ts` plans each job with its set-up at 6.8 minutes or less. That is a plan until a CI run shows it.

In CI run 53012255017, later that day and green in every job, 50 of 53 jobs ended within 8 minutes. Tooling 4/13 took 10.3, tooling 3/13 9.5 and the Docker proofs 11/11 8.3. Each slice compiled the Go code of the change again, since the cache of `setup-go` is keyed by `go.sum` alone. The job `go-build` now compiles it once for the slices, and the weights leave the compile out. Tooling and the rest round of the Docker proofs have 10 shards each, `cmd/guard` two parts, and the plan is 6.5 minutes or less for each job.

Checks run 53039142753, also of 31 December 2026, passed in full and reused no result, and each job ended within 8 minutes, set-up included. The slowest were tooling 6/10 and the Docker proofs 10/10 with 7.6. Still open: the higher limits in `checks.yml` are not lowered, and `npm-release.yml` is not measured here.

## Done on 1 January 2027 (change 01MB879AMNYRFANMV0HW81BQHZ)

In later runs one tooling slice took up to 8.6 minutes, as the saved times had aged. Each tooling file is now saved with the middle of its times in the full checks runs 53050762946, 53039142753, 53059347087 and 53059330194. Tooling has 12 slices, planned at 369 seconds or less, and the view has 3, planned at 331. The limit of 390 planned seconds is as it was. Saved times age, so a person reads them again when a job comes near 8 minutes. Checks run 53246187511 of 2 January 2027, on the pull request of change 01MB879AMNYRFANMV0HW81BQHZ, passed in every job and each job ended within 8 minutes, set-up included. The slowest were go-race 2/3 with 7.3, framework 1/4 and the Docker proofs 10/10 with 6.9, the Docker proofs 8/10 with 6.8 and tooling 12/12 with 6.5.

The release run 50010590520 of 17 December 2026 is now measured: of `npm-release.yml`, tooling 1/8 and 3/8 took 10.5 minutes, tooling 4/8 10.1, view 10.0, tooling 7/8 9.6, tooling 6/8 9.1, go 1/2 8.5, tooling 8/8 8.4 and framework 4/4 7.8. Every other job of it took 7 minutes or less.

Still open: `npm-release.yml` keeps its slices, and the higher limits in `checks.yml` and `npm-release.yml` are not lowered.
