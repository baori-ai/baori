---
id: "TD-01M6JRYPCPJS73VFS156RGPYP9"
title: "A write as a group's or agent step's orUse is not held to the approval of a write inside it"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/engine.go"
  - "runtime/internal/engine/write.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T07:56:37.643Z"
reopened_at: null
issue: null
closed_reason: "Engine.Check refuses at load a group or agent step that holds a write an approval binds when its orUse writes, through engine/check (hardening sweep 2, FR-4). Tests: TestAC7AWriteInTheOrUseOfAGroupHoldingABoundWriteIsRefusedAtLoad, TestTD01M6JRYPCPAFallbackStandingInForABoundWriteIsNamed."
---

## What

A write used as the `orUse` of a group or agent step is not held to the approval of a write inside that group. `checkApprovals` (runtime/internal/engine/write.go:99) goes up the fallback's own path, and `g.manual` has parent `g`, while the approved write is `g.refund`. Probed on ad4e3e2: `large` binds `refund`, `g{refund}` with `g.orUse` a write mapping 99999; approved at 140, the provider fails `g.refund`, `g.manual` sends 99999, run completed, no approval.refused.

## Why it is not a fix for this change

The compiler cannot emit it. `orUse` applies to step lines only (packages/baori/src/flow/nodes.ts:80), so a parallel is refused; the compiler emits no sequence step; and a sub-agent line accepts `.orUse` but `keyOrders.agent` (packages/baori/src/compile/emit/key-orders.ts:28) has no `orUse`, so it is dropped. Compiled and checked: `.step(Inner).orUse(ManualRefund)` gives a plan with no fallback. FR-40 covers a fallback of an approved write, and this is a fallback of a group. Only a hand-written plan reaches it, since the contract schema allows it (packages/contract/schema/plan.json:285).

## Follow-up

Have `Engine.Check` refuse at load a write inside the `orUse` of a group or agent step that holds a bound write. Or hold it, for every approved write under the origin. If the compiler bug below is fixed by emitting `orUse` on agent steps, this becomes reachable and must be fixed first.

## Resolution

`Engine.Check` now refuses at load, with a sentence naming the step, a group or agent step that holds a write an approval binds when its `orUse` holds a write (`check.FallbackOfBoundWrite` in runtime/internal/engine/check/fallback.go). The probed plan (`large` binds `refund`, `g{refund}`, `g.orUse` a write mapping 99999) never starts and nothing is sent. A fallback that does not write still loads. Named tests: `TestAC7AWriteInTheOrUseOfAGroupHoldingABoundWriteIsRefusedAtLoad` (runtime/internal/engine/group_binding_test.go) and `TestTD01M6JRYPCPAFallbackStandingInForABoundWriteIsNamed` (runtime/internal/engine/check/fallback_test.go).
