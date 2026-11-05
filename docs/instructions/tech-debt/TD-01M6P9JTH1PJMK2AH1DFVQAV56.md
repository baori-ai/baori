---
id: "TD-01M6P9JTH1PJMK2AH1DFVQAV56"
title: "custom.value takes any field on ten event names the guard writes with fixed keys, and by passes on every CUSTOM event"
kind: "debt"
severity: "low"
status: "open"
files:
  - "packages/contract/schema/events.json"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T16:44:57.732Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`packages/contract/schema/events.json` marks `custom.value` as `additionalProperties: true`. For twelve of the 22 names an `if`/`then` narrows it. For ten it does not, so any field passes (measured with ajv, `{"zz":1}` accepted): `approval.reminded`, `approval.escalated`, `budget.stopped`, `guard.blocked`, `agent.started`, `agent.finished`, `approval.skipped`, `run.parked`, `approval.bound`, `approval.refused`.

The guard writes fixed keys for most of these, for example `step`, `operationId` and `reason` in `writer.refuse` in `runtime/internal/engine/write.go`. They are not free data the way `shows`, `proposed`, `change` and `snapshot` are, which hold an author's own fields or the run context. RL-8b38 counts a map with `true` as closed, so it reports nothing.

`by` is declared on `$defs/custom`, for `write.reconciled`, and ajv accepts it on every CUSTOM event, for example `data.flow`.

## Why it is not fixed here

All ten names and their open value are on `main`. The closure this change made is at the event's root, which holds: a field of another event type is refused.

## Follow-up

Give the ten names a closed definition under the same `if`/`then` form, and move `by` under the `then` of `write.reconciled`. Regenerate the types and add examples.
