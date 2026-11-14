---
id: "TD-01M7GQ4K8Y1C4E7G9J2M5Q8T0W"
title: "A live connector call is reported as a guard log record, not a run event"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/connector/tool.go"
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

Each live call ends with one `live connector call` record in the guard's structured log (connection, tool, operation id, method, host, status, attempts, duration, outcome; never the key, query or body). It is not a custom event in the run's stream, so the living view and a run export do not show the attempts. The `connector.called` event still records each call. Pinned by TestAC43ALiveCallEndsWithOneRecordNamingItsPartsAndNoKeyQueryOrBody.

Fix: add a closed custom event for the attempts to the contract, with its schema, example and test.
