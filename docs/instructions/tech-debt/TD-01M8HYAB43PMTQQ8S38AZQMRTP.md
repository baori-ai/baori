---
id: "TD-01M8HYAB43PMTQQ8S38AZQMRTP"
title: "DigitalOcean request timeout and WebSocket or server-sent event behaviour are unmeasured"
kind: "gap"
severity: "low"
status: "open"
files:
  - "docs/drivers/digitalocean.md"
found_in:
  change: "01M8HT3D7RWRDKE506V8H6E9JV"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ea526ba5-460c-4bac-9a5e-16bb6df49599"
created_at: "2026-11-28T20:42:31.388Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The request timeout and the WebSocket and server-sent event behaviour of the DigitalOcean App Platform edge are not stated on its official limits page, and nothing measured them (change 01M8HT3D7RWRDKE506V8H6E9JV). A streaming answer and a long request on DigitalOcean are therefore not promised. docs/drivers/digitalocean.md "Open items" says so.

Today's behaviour is pinned by `digitalocean request timeout unmeasured` in test/debt-records-acceptance.test.ts, which reads the open item in docs/drivers/digitalocean.md and the driver source, so neither a promised timeout nor a streaming claim can appear without the measurement.

## Fix

Measure the edge's request timeout and a long-lived connection in a real account, record the numbers with the date in docs/drivers/digitalocean.md, and replace the pin with the measured values.
