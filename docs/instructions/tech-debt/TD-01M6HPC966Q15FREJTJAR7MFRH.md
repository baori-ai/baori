---
id: "TD-01M6HPC966Q15FREJTJAR7MFRH"
title: "Unique refusal says already done for a write that failed"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "runtime/internal/store/memory/ops.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "orchestrator"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-03T21:52:22.717Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

A unique claim is never released (store/memory/ops.go ClaimUnique), as INV-9 and design 4.3 require. But the refusal sentence then says "already done once for order 1042" for a write the provider declined or a person settled as not having happened, and that order can never be retried in this store. Spec-mandated for the slice; the sentence is false in those cases. Decide when the durable store arrives whether a failed operation releases its claim, and at least reword the sentence.
