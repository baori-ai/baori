---
id: "TD-01M8J666415WVVQWEGWEMKMX3A"
title: "Migration keys are not signed until the Go --print-pin gives a schema"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/cmd/deploy/rollback.go"
found_in:
  change: "01M8HT3D7RWRDKE506V8H6E9JV"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "ea526ba5-460c-4bac-9a5e-16bb6df49599"
created_at: "2026-11-28T23:00:03.435Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The release payload binds baori.migration-level and baori.migration-breaking only when the Go deploy step's --print-pin answer names a schema. Go has no source for the runtime's migration level today, so no release signs them, and the release record's migration flag stays untrusted and deletable (change 01M8HT3D7RWRDKE506V8H6E9JV, W10G-deploy decision 4, W10F decision 4). Close it by giving --print-pin the runtime's schema level and breaking marker.
