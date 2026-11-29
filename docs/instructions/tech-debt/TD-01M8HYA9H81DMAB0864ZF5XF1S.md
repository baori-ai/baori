---
id: "TD-01M8HYA9H81DMAB0864ZF5XF1S"
title: "Held wakes on Postgres use SKIP LOCKED, which no test has run on a live Postgres"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/store/sqlstore/heldtable/table.go"
found_in:
  change: "01M8HT3D7RWRDKE506V8H6E9JV"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ea526ba5-460c-4bac-9a5e-16bb6df49599"
created_at: "2026-11-28T20:42:29.761Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

Held wakes on Azure, Google Cloud and DigitalOcean (change 01M8HT3D7RWRDKE506V8H6E9JV, ruling OQ-N) are claimed with one `DELETE ... WHERE name IN (SELECT ... FOR UPDATE SKIP LOCKED) RETURNING` statement. On SQLite the writer lock does the same job and is run for real (two handles on one WAL file, 60 wakes). The Postgres `SKIP LOCKED` path is proven by statement shape only: no hermetic test has a live Postgres, so two real ticks racing on Postgres have not been run.

Today's behaviour is pinned by `TestAC57ThePostgresDialectSkipsRowsAnotherClaimHolds` in `runtime/internal/store/sqlstore/heldtable/table_test.go`.

## Fix

Run `TestAC58TwoTicksForcedTogetherNeverFireOneWakeTwice` against a real Postgres (a Docker scenario or a sandbox database) and keep the result in the docs.
