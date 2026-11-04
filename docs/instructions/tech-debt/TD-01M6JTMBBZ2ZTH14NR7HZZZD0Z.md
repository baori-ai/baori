---
id: "TD-01M6JTMBBZ2ZTH14NR7HZZZD0Z"
title: "A failed step's otherwise alert or handover tells nobody"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "runtime/internal/engine/step.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T08:25:55.826Z"
reopened_at: "2026-11-04T08:26:29.168Z"
issue: null
closed_reason: "Replaced by a corrected item: this body stated something about the worker or later work that was not verified."
---

## What
`afterFailure` (runtime/internal/engine/step.go:209) turns any `otherwise` into a stop when a step fails, and the `alert` action's outbox message is written only on a decline (runtime/internal/engine/approval.go:272). Probed: an approval with `otherwise: {action: alert, via: ...}` whose condition is malformed ends the run stopped, with an empty outbox. A failed step with `handover` tells nobody either.

## Why it is not a fix for this change
The modifiers `.orStop` and `.orHandOver` are all the compiler emits on an approval, so `alert` is hand-written only, and no write goes out. The handover message belongs to the later work on handing over.
