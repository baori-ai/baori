---
id: "TD-01M8HYACPKMGMKNVBGW1R56EBG"
title: "A release record's migration.breaking flag is not covered by the image signature"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/cmd/deploy/agentimage/kept.go"
found_in:
  change: "01M8HT3D7RWRDKE506V8H6E9JV"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ea526ba5-460c-4bac-9a5e-16bb6df49599"
created_at: "2026-11-28T20:42:32.986Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

Rollback without a rebuild (change 01M8HT3D7RWRDKE506V8H6E9JV, ruling OQ-H) refuses to roll back past a release whose record says `migration.breaking`. That flag lives in `.baori/releases/<target>-<environment>.json`, an untrusted file, and it is not covered by the customer's image signature. A deleted or changed flag cannot be detected, so the refusal is exact for honest records and best effort against tamper. The customer signature, the pin bundle and the bound runtime digest are all checked again before any cloud call.

Today's behaviour is pinned by `TestAC29AKeptImageWhoseRuntimePredatesANonAdditiveMigrationIsRefusedWithANamedReason` in `runtime/cmd/deploy/agentimage/kept_test.go`.

## Fix

Bind the migration marker into the simple-signing payload the customer signs (an optional key beside `baori.runtime-digest`) so Go reads it from the signed bytes, then drop the flag from the record.
