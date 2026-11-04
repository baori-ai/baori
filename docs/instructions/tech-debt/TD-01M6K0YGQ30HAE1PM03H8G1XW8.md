---
id: "TD-01M6K0YGQ30HAE1PM03H8G1XW8"
title: "A false condition on a group reading a failed step counts its approval as skipped for a write outside it"
kind: "bug"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/step.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T10:16:20.435Z"
reopened_at: null
issue: null
closed_reason: "Fixed by 45f9a1b in change 01M6K6D6H9B7D6HW3JH5ZRXY5A (FR-33): the guard refuses at load an approval inside a group with a condition when its bound write lies outside that group, whether or not anything failed. Proved by TestAFalseOnAGroupCannotCountItsApprovalAsSkippedForAWriteOutsideIt."
---

## What

A false condition on a group, read through a failed step, skips the approval inside it. A write bound from outside the group then counts that approval as skipped and is sent: `prepare` in runtime/internal/engine/step.go:96 has no failed-read check, and `skippedAt` honours the group's skip.

Reproduced by overlay on a hand-written plan: optional `screen` failing, sequence `g` with a condition reading `screen.risky` holding approval `large` binding `pay`, then `pay` outside `g`. `g` skipped, 0 requested, 1 send.

A compiled plan cannot reach it: `.when()` on a parallel line is refused with misplaced-modifier, and a write naming an approval inside a sub-agent is refused with approval-after-write. A `.when` on a compiled sub-agent skips its inner write with its inner approval, 0 sends. The compiled neighbour, a `.when` on a plain step, is a fix-now finding in the review, not this item.
