---
id: "TD-01M7GNXVF63JE34AQ1EXTFTZX5"
title: "Background run-search fill can overwrite a usage appended between its read and write"
kind: "bug"
severity: "low"
status: "closed"
files:
  - "runtime/internal/store/sqlstore/runs.go"
found_in:
  change: "01M7G7Y3234VWCWP1MWFRS4H7P"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "7e1c3dda-9c37-4eaa-b355-2c187a78ae4a"
created_at: "2026-11-15T22:40:57.291Z"
reopened_at: null
issue: null
closed_reason: "Fixed: FillRuns reads the run and its events and writes the fill in one transaction holding the run row, guarded on filled = 0. Proved by TestTD01M7GNXVF63JAUsageAppendedWhileItsRunIsFilledIsCountedInTheCost and TestTD01M7GNXVF63JARunFilledByItsOwnStartBeforeItsTurnIsLeftAsItsStartWroteIt in runtime/internal/store/sqlstore/fill_test.go."
---

## What

FillRuns in runtime/internal/store/sqlstore/runs.go reads a run and its events outside any transaction (LoadRun, Events), then writes runsearch.Fill in a separate transaction with no `AND filled = 0` guard and without holding the run row. A run stored before schema version 6 that is still running, waiting on an approval or parked after the upgrade can append a model.attempt (or RUN_FINISHED / error code) between the read and the write. AppendEvent's incremental cost/tokens/error_code change then lands first and the Fill overwrites it with the stale summary, so that run's cost per run stays below its summed usage events for good (AC-24). The first batch runs before the guard serves, so only runs beyond the first 200 unfilled ones, filled in the background while new events arrive, are exposed.

Fix: read the events and write the fill in one transaction that holds the run row as AppendEvent does (SELECT ... FOR UPDATE on Postgres, the write transaction on the embedded store), and write only `WHERE id = ? AND filled = 0`. Add a conformance case that appends a usage event between the fill's read and write.
