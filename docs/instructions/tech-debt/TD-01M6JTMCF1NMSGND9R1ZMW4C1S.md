---
id: "TD-01M6JTMCF1NMSGND9R1ZMW4C1S"
title: "A read tool's approval in the manifest compiles and is ignored"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/baori/src/compile/binds.ts"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T08:25:56.947Z"
reopened_at: null
issue: null
closed_reason: null
---

## What
A manifest may give a read tool `approval:`. It compiles (`peek-refund: { access: read, approval: largeRefund }`, with no such approval in the flow) because `bindsOf` skips anything but a write (packages/baori/src/compile/binds.ts:29), and the guard ignores it (runtime/internal/engine/write.go:116 runs only for writes). The read runs.

## Why it is not a fix for this change
A read sends no write, and the plan schema's `approval` says it authorises a write. An approval cannot be spent on a read: `.approval(X).step(Read)` alone is refused at build. The only cost is an author who believes a read is held. Refuse it in the same compiler work as TD-01M6JSZB33GJTMNZXPFJC969A3.
