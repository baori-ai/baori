---
id: "TD-01M6NTKRAX4XFX7TXPFBR7B7H4"
title: "remindAfter and escalateAfter are unread, and the run now stops at the deadline with nobody reminded"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "packages/contract/examples/refund/plan.json"
  - "runtime/internal/engine/expiry.go"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T12:23:19.625Z"
reopened_at: null
issue: null
closed_reason: "Fixed: remindAfter and escalateAfter are read on the expiry sweep. Each comes due once from creation (RemindAt, EscalateAt), Store.NudgeApproval marks it sent once while the approval is pending, and the guard writes approval.reminded or approval.escalated and tells the approval's own channels; escalation names escalateTo and adds no approver. The refund timings reach people once each before the 2 day stop (TestAC1TheRefundsReminderAndEscalationReachPeopleOnceBeforeItStops), an approval answered first is never nudged (TestAC2AnApprovalAnsweredBeforeItsReminderIsNeverNudged), and a busy run is reminded without the sweep waiting (TestAC3ARunWhoseDriveIsBusyIsRemindedWithoutTheSweepWaiting)."
---

## What

## What

`remindAfter` and `escalateAfter` stay unread by the engine. The refund plan promises a reminder at 4 hours and escalation at 1 day. Neither is sent, and since `within` is now enforced the run stops at 2 days. So a refund can stop with nobody reminded and no manager told.

## Follow-up

Read both in the guard, on the same sweep as `Engine.WatchExpiry`, and emit `approval.reminded` and `approval.escalated`, which the event schema already names.
