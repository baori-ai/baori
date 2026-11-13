---
id: "TD-01M6JMVC1NGV6YNAVK9NDY65P7"
title: "A canChange field with no digits in its proposed value has no limit and later conditions do not see it"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/store/memory/approval.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "orchestrator"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T06:44:54.444Z"
reopened_at: null
issue: null
closed_reason: "A change to a canChange field whose proposed value has no order makes every later approval of the same write that has a condition ask, whatever its condition says, and the write waits for it (hardening sweep 2, FR-7, ruling D-01M7B22RP1XPJSEPN2X3TPRGJT). Tests: TestAC11ACurrencyChangedOnOneApprovalAsksTheLaterConditionedApprovalAndTheWriteWaits, TestAC12EachChangeIsLimitedOrAsksTheLaterApprovalAndALaterConditionSeesIt, TestTD01M6JMVC1NAChangeToAFieldWithNoOrderIsNamed."
---

## What

The limit rule (`checkLimit` in runtime/internal/store/memory/approval.go) holds a number and a proposed text value with a digit in it to between zero and the proposed value (FR-39), so those no longer belong to this item. A canChange field whose proposed value is text with no digit in it, or a boolean, still takes any text, boolean or null, which is the rule as ruled and is right for a field with no order; that text may itself hold digits. A later approval's condition reading the original context never sees such a change, the same class as the four-eyes finding: a plan with canChange on currency, tier or recipient can move a write across a threshold or to another party on one approver, while its second approval's condition still reads the original. canChange is the plan author's explicit grant, so it is kept for this slice. Follow-up: have the compiler warn when a canChange field is text or boolean and a later binding approval has a condition, or settle this with the design 4.4 point 4 rerun when the contract can carry it.

## Resolution

By the owner's ruling D-01M7B22RP1XPJSEPN2X3TPRGJT (fail closed), an answer that changes a canChange field whose proposed value has no order (text with no digit, empty text, a boolean or null) records those fields on its binding (`Binding.Unordered`, from `approval.Unordered` in runtime/internal/store/approval/unordered.go). Every later approval that binds the same write and has a condition is then asked without reading its condition, with the reason on the approval, and the write waits for it. A number, or text with digits, stays held by the limit rule, and a later condition reads the changed value. Named tests: `TestAC11ACurrencyChangedOnOneApprovalAsksTheLaterConditionedApprovalAndTheWriteWaits` and `TestAC12EachChangeIsLimitedOrAsksTheLaterApprovalAndALaterConditionSeesIt` (runtime/internal/engine/approval_reask_test.go), `TestTD01M6JMVC1NAChangeToAFieldWithNoOrderIsNamed` (runtime/internal/store/approval/unordered_test.go).
