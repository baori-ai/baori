---
id: "TD-01M6NTKT6T0PN4SD5H3MPKFKV9"
title: "The refund example stream differs from the real stream by named tolerances"
kind: "debt"
severity: "low"
status: "open"
files:
  - "packages/contract/examples/refund/events.jsonl"
  - "test/worker-stream-shape.ts"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T12:23:21.541Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`packages/contract/examples/refund/events.jsonl` differs from the real stream. `test/worker-stream-shape.ts` allows exactly these, each by count at its step: `data.flow` once on `type` in the example only; the four tool call events of `fraud.history` in the real stream only; `approval.bound` once on `largeRefund` in the real stream only. Data values, show keys and `via` are not compared. The example stream also predates `expiresAt` on `approval.requested`.

## Follow-up

Clear this before the living view work, so the view is built on a stream the guard really emits: update the example, or make the guard emit `data.flow`, and drop the tolerances.
