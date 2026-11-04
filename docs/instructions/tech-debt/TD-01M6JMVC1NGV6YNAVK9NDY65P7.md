---
id: "TD-01M6JMVC1NGV6YNAVK9NDY65P7"
title: "A canChange field with no digits in its proposed value has no limit and later conditions do not see it"
kind: "gap"
severity: "medium"
status: "open"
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
closed_reason: null
---

## What

The limit rule (`checkLimit` in runtime/internal/store/memory/approval.go) holds a number and a proposed text value with a digit in it to between zero and the proposed value (FR-39), so those no longer belong to this item. A canChange field whose proposed value is text with no digit in it, or a boolean, still takes any text, boolean or null, which is the rule as ruled and is right for a field with no order; that text may itself hold digits. A later approval's condition reading the original context never sees such a change, the same class as the four-eyes finding: a plan with canChange on currency, tier or recipient can move a write across a threshold or to another party on one approver, while its second approval's condition still reads the original. canChange is the plan author's explicit grant, so it is kept for this slice. Follow-up: have the compiler warn when a canChange field is text or boolean and a later binding approval has a condition, or settle this with the design 4.4 point 4 rerun when the contract can carry it.
