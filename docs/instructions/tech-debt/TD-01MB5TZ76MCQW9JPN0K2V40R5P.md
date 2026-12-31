---
id: "TD-01MB5TZ76MCQW9JPN0K2V40R5P"
title: "A run whose store never takes the answer of a write runs on, and only the log says so"
kind: "bug"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/replay/open.go"
  - "runtime/internal/engine/run.go"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T10:40:13.456Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

A run whose store refuses the answer of a write again and again never ends, and only the log says so. A tool with a `reconcile` answers, but the store takes neither the operation nor the step, for example because the answer is too large for it. The run is left running, so that its write is not left behind. Each sweep or continue wake then asks the tool's own record, fails to save again and leaves the run running.

Found by the third late review with a probe: six drives, one send, six more groups of events, status running, and no person asked. Nothing is sent twice. Before, such a run ended as `store_failed`.

## Why it is not fixed now

Nothing is lost or paid twice, and the engine is not changed again so late before the release.

## Fix

Count the drives that end this way. After a few of them park the run for a person, or show it under Needs you.
