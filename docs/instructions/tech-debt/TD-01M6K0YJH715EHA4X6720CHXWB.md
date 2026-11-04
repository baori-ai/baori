---
id: "TD-01M6K0YJH715EHA4X6720CHXWB"
title: "Two failed-step behaviours survive mutation of the code that states them"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/failed_steps.go"
  - "runtime/internal/engine/failed_steps_test.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T10:16:22.293Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The code this item first named (`failed_read.go`, the failed marks in `scope.go`, `recordFailedInside`) was deleted by 0d8f2c2, and its six mutants went with it. Overlay mutations of `runtime/internal/engine/failed_steps.go`, run over the engine and server packages on 3d49719, leave two that survive:

- failed_steps.go:66: `hasFailed` without `store.StepRefused`. A refused step fails the run and passes up through its groups, so the only reader left is an approval running beside it in a parallel group; no test has one. This mutant can skip an approval.
- failed_steps.go:51: passing `fell` instead of `missed || fell`. The children of a group that never ran drop out of the list, which still holds the group itself, so the false still asks and only the names shown change.

A third survivor, removing the skipped step's early return at failed_steps.go:39, changes nothing: a skipped step has no failed status and nothing under it has a result. Add a test for each of the two.
