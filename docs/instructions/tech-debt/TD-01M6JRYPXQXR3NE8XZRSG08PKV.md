---
id: "TD-01M6JRYPXQXR3NE8XZRSG08PKV"
title: "orUse on a sub-agent line is silently dropped by the compiler"
kind: "bug"
severity: "medium"
status: "closed"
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
closed_reason: "The compiler refuses .orUse on a sub-agent line with the catalog code sub-agent-fallback and never emits it (hardening sweep 2, FR-5). Tests: AC-8 and AC-9, TD-01M6JRYPXQ in packages/baori/test/compile-or-use.test.ts."
---

## What

`.step(SubAgent).orUse(Fallback)` compiles without complaint and the fallback is silently left out of the plan. `resolveStep` (packages/baori/src/compile/resolve/step.ts:44) sets `orUse` on the agent step, and `serializeStep` keeps only the keys of `keyOrders.agent` (packages/baori/src/compile/emit/key-orders.ts:28), which has no `orUse`. The author believes there is a fallback; at run time a failed sub-agent fails with no fallback.

## Why it is not a fix for this change

It predates this change, sits in packages/baori, and fails closed: nothing extra is sent.

## Follow-up

Refuse `.orUse` on a sub-agent line with a sentence. Do not emit it unless the group fallback debt is closed first, since an emitted fallback would escape the approval.

## Resolution

`resolveStep` (packages/baori/src/compile/resolve/step.ts) now refuses `.orUse` on a line whose step kind keeps no `orUse` in the plan, which is a sub-agent line, with the new catalog entry `sub-agent-fallback`: the sentence names the sub-agent, the line and the flow, the class file that holds the flow, and the fallback class. Nothing is emitted, and a build writes no plan. Named tests in packages/baori/test/compile-or-use.test.ts: `AC-8: building an agent with .step(SubAgent).orUse(Fallback) fails with the catalog code naming the file and line` and `AC-9, TD-01M6JRYPXQ: compiling a sub-agent line with .orUse gives the catalog code and no plan, so a silent drop fails`. The title test that pinned the silent drop is gone.
