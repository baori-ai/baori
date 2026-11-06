---
id: "TD-01M6JPV85NDC5727H9C0RNXX0K"
title: "A fallback write is not held to what its primary write's approval approved"
kind: "gap"
severity: "high"
status: "closed"
files:
  - "runtime/internal/engine/step.go"
  - "runtime/internal/engine/write.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T07:19:47.628Z"
reopened_at: null
issue: null
closed_reason: "Closed by ad4e3e2: a write fallback of an approved write is held to the approved values (FR-40, D-01M6JQ19F2MB7MHMPYA86068XM)."
---

## What

A fallback write of a bound write is not held to what was approved. `checkApprovals` (runtime/internal/engine/write.go:97) looks up approvals by the write's own path, and `refund.manualRefund` has none. Probed on cec06e5: `large` binds `refund`, approved with amount 140; the provider fails `refund`; `refund.manualRefund` is mapped with amount 99999 and sent, run completed, no `approval.refused`. The same drift on `refund` itself is refused (AC-6). The contract's refund plan has this shape: `refund` has `orUse` `manualRefund` (packages/contract/examples/refund/plan.json).

## Why it is deferred

It predates this change and is outside the FR-36 to FR-39 diff. Design 4.4 point 5 says only when a fallback may run, and nothing says a binding covers it. A fallback may have another tool and another input shape, so the digest check cannot be reused as it stands: this needs a ruling. The SDK gives a fallback the line's wiring (packages/baori/src/compile/resolve/step.ts:38), so a compiled fallback normally maps the approved values; only the guard's independent check is missing.

## Follow-up

Decide whether an approval covers its write's fallback, then hold every field the two inputs share to the approved value, refusing otherwise.
