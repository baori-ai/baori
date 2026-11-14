---
id: "TD-01M6JPV7PPXEN7XQWEP5HSQ82A"
title: "The guard loads a plan where two writes share a bound id, and the other write runs unbound if it names no approval"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/approval.go"
  - "runtime/internal/plan/decode.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T07:19:47.148Z"
reopened_at: null
issue: null
closed_reason: "plan.Decode refuses an approval whose binds names no write of its own plan, or a write when another write in its reach shares the id, sub-agents included (hardening sweep 2, FR-3). Tests: TestAC6AnApprovalWhoseBoundWriteSharesItsIDWithASubAgentWriteIsRefusedAtLoad, TestTD01M6JPV7PPEveryApprovalBindsExactlyOneWriteInItsReach."
---

## What

The guard loads a plan in which two writes share the id an approval binds. With an exact match, `boundCandidates` (runtime/internal/engine/approval.go:97, called `resolveBound` when probed) binds that step and the other write gets no binding and no check. Probed on cec06e5: steps `sub{refund}`, `large` binding `refund`, `refund` sends `sub.refund` amount 99999 with no refusal, and so does `large`, `both{flow{refund}}`, `refund`, where the nested write runs after the approval.

Since FR-43 this holds only for a write naming no approval: a write that names the approval and is not bound by it is refused with `approval.refused` and sends nothing.

## Why it is not a fix for this change

An approval authorises one write. The contract says "the write step this approval authorises" (packages/contract/schema/plan.json:628), design 3.3 step 6 sets `binds` to that tool's step, and `bindsOf` (packages/baori/src/compile/binds.ts:33) binds only the next write. A second write after it is unbound in a compiled plan too. The compiler cannot produce this state: `checkIds` (packages/baori/src/compile/lines.ts:80) refuses one id twice across a flow and its parallel entries. A sub-agent has its own unit and plan, and its write is not the parent approval's to cover. So only a hand-written plan reaches it, and whoever writes that plan can also leave the approval out.

## Follow-up

Have `plan.Decode` (runtime/internal/plan/decode.go) refuse, with a sentence, a plan where an approval's `binds` could name more than one write in its reach, or names no write. That also turns the runtime failures on ambiguity into load errors.

## Resolution

`plan.Decode` now refuses, with a sentence naming the approval, a plan where an approval's `binds` names no write of its own plan, or names one when another write in its reach, a sub-agent's included, has the same id. No run of such a plan starts. The engine tests that pinned the runtime handling of these plans now hold the load refusal. Named tests: `TestAC6AnApprovalWhoseBoundWriteSharesItsIDWithASubAgentWriteIsRefusedAtLoad` and `TestTD01M6JPV7PPEveryApprovalBindsExactlyOneWriteInItsReach` (runtime/internal/plan/binds_test.go).
