---
id: "TD-01M8XZ01TXYGHKHQ04ZW59DYAS"
title: "Connector Docker proofs are killed under the full gate on 16 GB"
kind: "debt"
severity: "medium"
status: "closed"
files:
  - "runtime/cmd/connector/road_e2e_test.go"
  - "scripts/dockerproofs.mjs"
found_in:
  change: "01M8XBJFBS8NPNA5KTGJJFGTRJ"
  issue: null
  stage: null
found_by: "orchestrator"
session: "51db1067-e7bb-4416-9853-590640bd1296"
created_at: "2026-12-03T12:45:15.927Z"
reopened_at: null
issue: null
closed_reason: "Main fixed the cause in 7ed6d630: every test wiring carries its test's context and the test clocks end a sleep once it ends, so no retention sweep outlives its test. After merging main the package peaks at 537 MB under race in 11 s."
---

## What

## What happens

On a 16 GB machine, `npm run test:dockerproofs` inside the full `paqad-ai checks run` sometimes loses the `runtime/cmd/connector` package. In one run the Go test binary was killed (`signal: killed`, no test failure). In another, `TestUE37RollbackAndTrustedRootRefuseWhatIsNotSignedOnTheWiredRoad` saw `connection reset by peer`. Both happened while the race detector ran several packages next to the Docker services.

## Evidence (3 December 2026)

- The full gate passed `test:dockerproofs` once on this branch, then failed it twice, each time in this package only.
- Run alone, the package passes: `ok runtime/cmd/connector 437.097s` (`BAORI_DOCKERPROOFS_PATH=./cmd/connector/ BAORI_DOCKERPROOFS_PACKAGES=1`). The single test passes in 0.10 s.
- The change that found this does not touch `runtime/cmd/connector`.

## Fix to consider

Run the connector proof package on its own in `scripts/dockerproofs.mjs` (after the parallel packages), or lower `-p` for the Docker proofs when the checks gate runs them, so the gate does not depend on spare memory.

## Cause and fix (4 December 2026)

Memory, not Docker. A heap profile of `go test -race ./cmd/connector` on a laptop, with no Docker at all, held 10 GB in use at the end, 97% of it in `wiring.sweep` writing `connector: retention:` lines into the test log buffers. The test clocks `chainClock` and `wireClock` returned from `Sleep` at once, and many test wirings had no context, so their retention sweeps looped with no pause for as long as the package lived. The process peaked near 20 GB on the laptop and reached 14 GB on the CI runner before it shut down. Running the package alone or in its own job only moved the limit.

Main fixed it in `7ed6d630` (decision "test wirings stop their sweeps when their test ends"): every test wiring carries the test's context, both clocks return the context's error once it ends, and `TestEveryTestWiringEndsWithItsTest` fails a wiring with no context. Pull request 102 had a second fix for the same cause, clocks that block until their context ends; it was dropped when main was merged, so one fix remains. On the merged tree the same race run peaks at 537 MB and takes 11 seconds. No production code changed: `scheduler.SystemClock` already returns when its context ends.
