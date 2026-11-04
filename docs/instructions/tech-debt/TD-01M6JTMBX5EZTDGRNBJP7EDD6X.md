---
id: "TD-01M6JTMBX5EZTDGRNBJP7EDD6X"
title: "Nothing pins a gate's RUN_ERROR when the worker is unreachable"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/step.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T08:25:56.376Z"
reopened_at: null
issue: null
closed_reason: null
---

## What
Mutating `gateFailure`'s Unreachable branch (runtime/internal/engine/step.go:220) leaves every engine and worker test green. The behaviour is right: a probe with a closed port gives RUN_ERROR with code worker_unreachable and FR-29's address. But `TestAGateTheWorkerCouldNotEvaluateFailsTheRunAndDoesNotStopIt` uses `wire.ErrNoAnswer`, which is not unreachable, so nothing pins a gate's RUN_ERROR.

## Why it is not a fix for this change
A test gap with correct behaviour. Add a case with a closed port to that test.
