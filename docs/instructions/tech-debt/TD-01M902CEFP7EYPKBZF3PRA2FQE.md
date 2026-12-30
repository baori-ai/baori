---
id: "TD-01M902CEFP7EYPKBZF3PRA2FQE"
title: "The worker does not reconcile a call whose answer was lost: a rerun may call the connector twice"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "Add a reconcile call to the worker: before it repeats a call with an unknown outcome, it asks the connector whether the call happened. Out of scope for change 01M8ZXX2HN9Y017R16WYKCZJ11."
found_in:
  change: "01M8ZXX2HN9Y017R16WYKCZJ11"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ede8ade4-7021-4742-bd80-d9ecf614f8fd"
created_at: "2026-12-04T08:22:56.713Z"
reopened_at: null
issue: null
closed_reason: "The guard asks the worker's /reconcile about a write whose answer was lost, after the same-id retry and before it parks the run; write_reconcile_test.go proves it. Live connector tools do not pass the worker and keep parking."
---

## What

## What

runtime/internal/engine

## Fix

P3-05 Option B of the 4 December Docker test pass. When the worker dies after a connector call went out and before its answer was saved, the run is resumed from its record but nothing asks the connector what happened to that call.
