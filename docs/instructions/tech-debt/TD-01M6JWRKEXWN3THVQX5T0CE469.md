---
id: "TD-01M6JWRKEXWN3THVQX5T0CE469"
title: "A duplicate cost key merges into the run total"
kind: "debt"
severity: "low"
status: "open"
files:
  - "runtime/internal/worker/client.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T09:03:12.335Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What
A same-key duplicate of `cost` merges in Go where JSON.parse keeps the last, and the case check sees only the last. Probed on /execute: `{"cost":{"money":{"amount":1,"currency":"EUR"}},"cost":{"tokensIn":5}}` totals money 1 and tokens 5, and `{"cost":{"MONEY":{"amount":9,"currency":"EUR"}},"cost":{"tokensIn":5}}` passes the check and totals money 9. runtime/internal/worker/client.go:101 decodes the whole answer. It reaches cost.updated and RUN_FINISHED.

## Why it is not a fix for this change
Accounting only: budget enforcement is a non-goal of this slice, a run over a declared budget carries on either way, nothing on the approval or write path reads a cost, and JSON.stringify cannot emit a duplicate. Decode cost from the last key alone when budgets are enforced.
