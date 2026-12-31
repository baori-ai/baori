---
id: "TD-01MB5PKC9AAT8HH25S2G65NM4A"
title: "Stop and Cancel end a run whose write has no known outcome, and nobody is asked about it after"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/internal/engine/control/act.go"
  - "runtime/internal/engine/engine.go"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T09:23:51.143Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

A person who presses Stop, or Cancel on a held run, ends a run that is parked on a write with no known outcome. The table of the controls says so ("Cancelled, with a reason"), and the event names the control. After that the run is final, so the write is no longer listed under the open writes and nobody is asked whether it happened. `acting.End` in `runtime/internal/engine/engine.go`, called from `control.Acting.Move`.

Found by reading, while going through every place that ends a run while a write may be open. All other places now park the run first.

## Why it is not fixed now

It is what the person asked for and what the plan of the controls says. Changing it means a decision: Stop could leave such a run parked and say how many stayed, as the choice for the waiting runs of a release already does (`Stays`).

## Fix

Let Stop and Cancel leave a run parked while one of its writes has no known outcome, and list it in the answer, or keep the write listed under Needs you after the run ended.
