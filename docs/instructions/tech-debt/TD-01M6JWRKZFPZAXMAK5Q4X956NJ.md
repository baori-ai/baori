---
id: "TD-01M6JWRKZFPZAXMAK5Q4X956NJ"
title: "A retry refused after its record reports attempt 2 with one send"
kind: "debt"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/write.go"
  - "runtime/internal/store/memory/ops.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T09:03:12.865Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What
A retry refused after its record leaves the operation's attempt at 2 though one request left. Probed: write.sent attempt 1, then write.reconciled attempt 2 from the person's settlement. runtime/internal/store/memory/ops.go:30 moves the attempt in CreateOperation, before ClaimUnique at runtime/internal/engine/write.go:176 can fail, and runtime/internal/engine/answer.go:165 reports op.Attempt. Refusals before the record (changed input, approval) report attempt 1.

## Why it is not a fix for this change
The memory store cannot reach it: its ClaimUnique never errors and the holder always wins, so only the test's wrapper gets there. write.sent stays the true count of sends. A durable store whose claim can fail should move the attempt only when the request leaves.
