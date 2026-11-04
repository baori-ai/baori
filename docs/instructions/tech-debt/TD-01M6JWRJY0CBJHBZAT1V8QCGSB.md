---
id: "TD-01M6JWRJY0CBJHBZAT1V8QCGSB"
title: "An unreadable condition on an optional sub-agent passes over the gates inside it"
kind: "gap"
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
created_at: "2026-11-04T09:03:11.794Z"
reopened_at: null
issue: null
closed_reason: "Fixed by FR-51 under D-01M6JXJ71FHQZGPMPTPGKEXP2W: a group holding a gate fails the run on an unreadable condition (b46934d)."
---

## What

## What
An optional sub-agent whose own condition cannot be read carries on, and the gates inside it are never asked. Probed: optional agent step with a condition answering `{}`, holding a gate that would answer false, then a plain write: gate asked 0 times, run completed, write sent. runtime/internal/engine/step.go:98 fails the group early and step.go:202 carries on. A stated worker failure takes the same path, so a conforming worker whose condition throws reaches it. The compiler allows it by source: `when` and `optional` both apply to a step line (packages/baori/src/flow/nodes.ts:77) and packages/baori/src/compile/sub-agent.ts:65 emits both on an agent step. An approval is not bypassed: a bound write outside such a group is refused, probed with 0 sends.

## Why it is not a fix for this change
The decision under FR-46 says a condition on a non-gate step follows that step's settings, and a well-formed false skips the same gates. Whether FR-46 should reach a group holding a gate is for the owner. The fix, if chosen, marks the failure as GateUnread when the step's plan holds a gate.
