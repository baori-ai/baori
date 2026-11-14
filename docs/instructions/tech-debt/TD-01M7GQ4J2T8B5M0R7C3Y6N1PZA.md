---
id: "TD-01M7GQ4J2T8B5M0R7C3Y6N1PZA"
title: "The live vendor smoke tests have not been run against the vendors"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "test/connector-live-smoke.test.ts"
  - "runtime/internal/connector/smoke_live_test.go"
found_in:
  change: "01M7D0XX05ZQK2KE6068BS0NDH"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-14T18:00:00.000Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

Each first-party connector (Stripe, Slack, Google Drive, Notion, SharePoint) has one opt-in read smoke, off unless BAORI_LIVE_SMOKE=1, BAORI_SMOKE_BUILD, its keys and BAORI_SMOKE_<DRIVER>_INPUT are set. The owner has not run them yet, so no live answer from a real vendor has been seen by the executor. Pinned by `AC-45: every vendor smoke is off by default and says what to set` in test/connector-live-smoke.test.ts.

Fix: the owner runs each smoke in the vendor's test mode or a test workspace and records the outcome here.
