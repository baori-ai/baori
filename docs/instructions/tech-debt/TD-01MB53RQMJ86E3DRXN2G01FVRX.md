---
id: "TD-01MB53RQMJ86E3DRXN2G01FVRX"
title: "A run that failed on a model fault still counts as the refusal an eval expects"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "packages/baori/src/cli/test/run-on-guard.ts"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T03:54:43.669Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`runOn` in `packages/baori/src/cli/test/run-on-guard.ts` reads a run that ended `failed` as `refused`. A case with `refused: true` therefore also passes when the model service failed in the middle of the run. The score reaches the signed gate receipt. A start the guard could not do no longer counts (`eval-run-not-started`); a run that failed after it started still does.

Found by reading in the early review of TypeScript (minor 4, AC-129).

## Why it is not fixed now

The run's answer does not say why it failed in a form a program can read: a step that refused and a model that did not answer both give `failed` and a sentence. Telling them apart needs a named reason on a failed run, which is a change of the contract with its schema, example and types.

## Fix

Give a failed run a closed reason (`refused-by-step`, `model-fault`, `limit`), count only the first as a refusal, and end the measurement on the second.
