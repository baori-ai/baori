---
id: "TD-01M6JTNWJN0YW9KKVY25X2ZBYG"
title: "A step that fails with otherwise alert or handover informs no one"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/step.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T08:26:46.214Z"
reopened_at: null
issue: null
closed_reason: null
---

## What
`afterFailure` (runtime/internal/engine/step.go:195) turns any `otherwise` into a stop when a step fails, and the `alert` action's outbox message is written only on a decline (runtime/internal/engine/approval.go:272). Probed: an approval with `otherwise: {action: alert, via: ...}` whose condition is malformed ends the run stopped with an empty outbox. `handover` is the same: the run stops, and no message or event names who it was handed to. `.orHandOver` is compiled, `alert` on an approval is hand-written only.

## Why it is not a fix for this change
No write goes out and the run ends where the plan says. What is missing is telling someone, and FR-14 speaks only of a decline. Needs a decision on what a handover does on a failure.
