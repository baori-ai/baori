---
id: "TD-01M8XZ01TXYGHKHQ04ZW59DYAS"
title: "Connector Docker proofs are killed under the full gate on 16 GB"
kind: "debt"
severity: "medium"
status: "open"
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
closed_reason: null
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
