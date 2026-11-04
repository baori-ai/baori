---
id: "TD-01M6JSZB33GJTMNZXPFJC969A3"
title: "The compiler lets through a fallback naming an approval, and a write naming an approval an earlier write took"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/baori/src/compile/binds.ts"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "documentation_sync"
found_by: "documentation_sync"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T08:14:27.414Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

`bindsOf` (packages/baori/src/compile/binds.ts:19) checks a write's `approval:` only for placed lines, and only that an approval by that id came before it. Two shapes compile: a fallback (`.step(PeekRefund).orUse(IssueRefund)`) naming an approval is not a placed line, so nothing checks it; and in `.approval(X).step(ManualRefund).step(IssueRefund)` the first write takes the binding while the second names X, so X binds a write other than the one that names it. Design 3.3 step 6 and its as-built note say otherwise.

## Why it is not a fix for this change

Nothing goes out unapproved: the guard refuses both at run time with `approval.refused` (`boundByTheNamedApproval`, runtime/internal/engine/write.go, proven by AC-40). The cost is that the author learns at run time, not at build time.

## Follow-up

Have the compiler check a fallback's `approval:` and refuse a write naming an approval that binds another write.
