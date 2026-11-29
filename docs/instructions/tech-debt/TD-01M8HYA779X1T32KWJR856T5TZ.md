---
id: "TD-01M8HYA779X1T32KWJR856T5TZ"
title: "The Azure driver has not been run on a live subscription"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "docs/drivers/azure.md"
  - "runtime/internal/drivers/azure/driver.go"
found_in:
  change: "01M8HT3D7RWRDKE506V8H6E9JV"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ea526ba5-460c-4bac-9a5e-16bb6df49599"
created_at: "2026-11-28T20:42:27.394Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The Azure driver (change 01M8HT3D7RWRDKE506V8H6E9JV) is proven only on httptest fakes of the shapes in Microsoft's pages. No run has used a real subscription. docs/drivers/azure.md "Open items for a live account" lists what a live run must confirm: `If-Match` on a Container Apps update, the subscription-scope permissions read, the Container Registry create call at api-version 2025-04-01, the registry oauth2 calls, a run-job start with an environment override, server-sent events through the ingress, and the PostgreSQL, job and due-job start times. The estimate of about 23.98 USD a month is a dated table, not a measurement.

Today's behaviour is pinned by `TestAC41TheAzureDriverPassesTheSharedSuiteUnchangedOnTheArmFake` in `runtime/internal/drivers/azure/driver_test.go`.

## Fix

Run the driver once in a throwaway subscription, record each open item's real answer in docs/drivers/azure.md, and move the matching fake answer to what Azure gives.
