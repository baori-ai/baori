---
id: "TD-01M6HPC8NNCVAFSVRF8NWQ3WPQ"
title: "The secret test cannot fail while the guard reads no secret"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/refund_test.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "orchestrator"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-03T21:52:22.188Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

TestTheWorkerAndTheEventsNeverSeeASecretValue (engine/refund_test.go:131) sets PAYMENTS_KEY in the environment, yet no guard code reads the environment and no test config holds the value, so nothing can carry it and the test cannot fail today. AC-23 asks for a test config holding the value. It becomes meaningful when the guard handles secrets. Fix: when secrets enter the guard, feed the value through the path that really holds it.
