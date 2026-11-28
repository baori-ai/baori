---
id: "TD-01M8HYA7ZZM43N1T6FPHE6HXQ5"
title: "The Google Cloud driver has not been run on a live project"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "docs/drivers/gcp.md"
  - "runtime/internal/drivers/gcp/driver.go"
found_in:
  change: "01M8HT3D7RWRDKE506V8H6E9JV"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ea526ba5-460c-4bac-9a5e-16bb6df49599"
created_at: "2026-11-28T20:42:28.185Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The Google Cloud driver (change 01M8HT3D7RWRDKE506V8H6E9JV) is proven only on fakes of the documented shapes. No run has used a real project. docs/drivers/gcp.md "Debt and open items" G1 to G8 name what a live run must confirm: each call and operation shape, the `trafficStatuses` of a rolled back service, the `invokerIamDisabled` front door, the Cloud SQL start time after Wake, the project quotas, Cloud Scheduler regions, and that no WebSocket gateway exists.

Today's behaviour is pinned by `TestAC47TheGoogleCloudDriverPassesDrivertestOnFakesOfTheDocumentedShapes` in `runtime/internal/drivers/gcp/driver_test.go`.

## Fix

Run the driver once in a throwaway project, record each real answer in docs/drivers/gcp.md and move the fakes to match.
