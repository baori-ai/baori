---
id: "TD-01M6JPV8MHSZDXJV3ZPR21VZM3"
title: "A canChange text value with digits that is not a plain decimal cannot be changed"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/store/memory/approval.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T07:19:48.104Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

Any canChange text value holding a digit that is not a plain decimal can no longer be changed. `checkTextRange` (runtime/internal/store/memory/approval.go:126) refuses every change to it. Probed on cec06e5: `1,200.00` to `1,200.00` (the same text) and to `100`, `NL91ABNA0417164300` to `XX99`, `order 1042` to `order 1042 urgent`, `140 EUR` to `100 EUR` are all refused.

## Why it is acceptable now

It fails closed: the approver can still approve unchanged or decline, and no write goes out wrongly. The refund flow does not reach it: its only canChange field is `amount`, typed number in the write's input and fed from a numeric `order.total` (packages/contract/examples/refund/plan.json). It is what the second review's ruling (c) asked for.

## Follow-up

Let a plan say a field is free text, or at least accept a change equal to the current value. Formatted money needs a parser agreed with the worker.

Partly met: an approval step may now mark such a field `text` in `changeKinds`, which admits any changed string, and `start` or `end` for ISO times (an end must stay after its start). A field with no mark still fails closed as described above.
