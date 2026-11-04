---
id: "TD-01M6K0YHAQQSNDXCTYYMV3QR8E"
title: "An approval in a parallel group can evaluate before a sibling it reads has finished"
kind: "bug"
severity: "medium"
status: "open"
files:
  - "runtime/internal/engine/group.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T10:16:21.063Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

An approval in the same parallel group as a step it reads can evaluate before that step finishes, so a healthy true reads as false and a bound write outside the group is sent. Nothing orders children in runtime/internal/engine/group.go:13.

Reproduced by overlay on a hand-written plan: parallel `g` with `screen` held until the condition was asked and answering risky true, approval `large` reading `screen.risky`, then `pay`. Approval skipped, 0 requested, 1 send.

A compiled plan cannot reach it: `step(Large)` in a parallel is refused with not-a-step, an entry has no `.when`, and a sibling read through a mapping is refused with later-key. A plan check in the guard that refuses an approval reading a sibling would close it for hand-written plans.
