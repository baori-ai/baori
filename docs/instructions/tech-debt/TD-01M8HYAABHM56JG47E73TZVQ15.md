---
id: "TD-01M8HYAABHM56JG47E73TZVQ15"
title: "BAORI_MEMORY_KEY is not created on Google Cloud"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "docs/drivers/gcp.md"
  - "runtime/internal/drivers/gcp/compute.go"
found_in:
  change: "01M8HT3D7RWRDKE506V8H6E9JV"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ea526ba5-460c-4bac-9a5e-16bb6df49599"
created_at: "2026-11-28T20:42:30.597Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The Google Cloud driver (change 01M8HT3D7RWRDKE506V8H6E9JV) does not create the runtime's `BAORI_MEMORY_KEY`. AWS keeps it in Secrets Manager and Azure and DigitalOcean make one at attach, but on Google Cloud the customer must create it in Secret Manager and give the service account access, or memory's personal fields and stored run inputs are not sealed under it. docs/drivers/gcp.md names this as G7 and under "Secret store".

Today's behaviour is pinned by `memory key not created` in test/debt-records-acceptance.test.ts (the source of the gcp package carries no `BAORI_MEMORY_KEY` setting) and by the doc statement it reads.

## Fix

Create a Secret Manager secret at attach, grant the service account `secretAccessor` on it, mount it as `BAORI_MEMORY_KEY`, and delete the pin in the debt suite.
