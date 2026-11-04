---
id: "TD-01M6JPV9JHCQZ40SC84QNEJSSY"
title: "Approval events do not carry the revision, so a stream client must read it with GET"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "packages/contract/schema/events.json"
  - "runtime/internal/engine/answer.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T07:19:49.064Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

`approval.requested` and `approval.answered` do not carry `Approval.revision`, so a client following the event stream must GET /api/approvals before it can answer. The events contract is unchanged (packages/contract/schema/events.json).

## Why it is deferred

It is not a safety gap. Every answer names the revision it read and a stale one gets 409, so a client that lags behind the stream cannot answer past a change. The cost is one extra read, and a retry after a 409.

## Follow-up

Add `revision` to both events when the contract next opens, for the living view milestone.
