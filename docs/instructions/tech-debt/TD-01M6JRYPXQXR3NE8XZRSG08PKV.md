---
id: "TD-01M6JRYPXQXR3NE8XZRSG08PKV"
title: "orUse on a sub-agent line is silently dropped by the compiler"
kind: "bug"
severity: "medium"
status: "open"
files:
  - "packages/baori/src/compile/emit/key-orders.ts"
  - "packages/baori/src/compile/resolve/step.ts"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T07:56:38.187Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

`.step(SubAgent).orUse(Fallback)` compiles without complaint and the fallback is silently left out of the plan. `resolveStep` (packages/baori/src/compile/resolve/step.ts:44) sets `orUse` on the agent step, and `serializeStep` keeps only the keys of `keyOrders.agent` (packages/baori/src/compile/emit/key-orders.ts:28), which has no `orUse`. The author believes there is a fallback; at run time a failed sub-agent fails with no fallback.

## Why it is not a fix for this change

It predates this change, sits in packages/baori, and fails closed: nothing extra is sent.

## Follow-up

Refuse `.orUse` on a sub-agent line with a sentence. Do not emit it unless the group fallback debt is closed first, since an emitted fallback would escape the approval.
