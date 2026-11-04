---
id: "TD-01M6JZ2QB9FY2CXM6MZQ61PDRY"
title: "A bound write mapping a step after its approval compiles and can never be sent"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/baori/src/compile/binds.ts"
  - "runtime/internal/bind/check.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T09:43:41.145Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

A bound write whose mapping reads a step that runs between the approval and the write compiles and can then never be sent. Compiled and probed over HTTP: `.approval(Large).step(Track).optional().step(PayNote).with((c) => ({ ..., note: c.track }))`. If `track` fails, the field is absent at binding and null at execution, and if it succeeds it is a new value. Both give `approval.refused` naming `note`, 0 sends, run failed. The forms `note: c.track?.id` with `track` failed (absent both times) and `note: c.track?.id ?? null` (null both times) pass, and refuse once `track` answers.

## Why it is not a fix for this change

It fails closed and FR-15 and FR-49 ask for exactly this refusal: no person saw that value. Only the failed branch of the bare form is newly refused by 6857c6f. The gap is that the author learns at run time.

## Follow-up

The compiler could refuse a bound write's mapping that reads a key added after the approval, other than the approval's own keys.
