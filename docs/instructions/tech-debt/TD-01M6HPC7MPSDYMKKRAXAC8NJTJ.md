---
id: "TD-01M6HPC7MPSDYMKKRAXAC8NJTJ"
title: "events.json does not declare by on write.reconciled or unverified names"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/contract/schema/events.json"
  - "runtime/internal/engine/answer.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "orchestrator"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-03T21:52:21.134Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The person's name on write.reconciled sits in a top-level `by` that events.json does not declare. It validates only because the custom event is open (schema custom has no additionalProperties) while writeValue is closed. approvalAnswered is closed too, so `unverified` reaches only the store's Answer, and a settlement's name is marked unverified nowhere (engine/answer.go Settlement). A reader of the stream sees names as if verified, and the TypeScript types do not know the field. INV-7 keeps this out of this change. Fix: declare `by` and `unverified` in events.json in a contract change.
