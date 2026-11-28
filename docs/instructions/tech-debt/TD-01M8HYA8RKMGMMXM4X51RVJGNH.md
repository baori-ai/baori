---
id: "TD-01M8HYA8RKMGMMXM4X51RVJGNH"
title: "The DigitalOcean driver has not been run on a live account"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "docs/drivers/digitalocean.md"
  - "runtime/internal/drivers/digitalocean/driver.go"
found_in:
  change: "01M8HT3D7RWRDKE506V8H6E9JV"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ea526ba5-460c-4bac-9a5e-16bb6df49599"
created_at: "2026-11-28T20:42:28.972Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The DigitalOcean driver (change 01M8HT3D7RWRDKE506V8H6E9JV) is proven only on httptest fakes of the shapes in the openapi specification. No run has used a real account. The estimate of 25.15 USD a month (5 app, 15.15 database, 5 registry) is a dated table. Scale to zero is a private preview, so Sleep and Wake are unsupported.

Today's behaviour is pinned by `TestDigitalOceanDriverPassesDrivertestOnHttptestFakes` in `runtime/internal/drivers/digitalocean/driver_test.go`.

## Fix

Run the driver once in a real account, record the answers in docs/drivers/digitalocean.md and move the fakes to match.
