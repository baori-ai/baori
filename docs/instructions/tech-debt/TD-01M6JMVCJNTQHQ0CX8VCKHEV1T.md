---
id: "TD-01M6JMVCJNTQHQ0CX8VCKHEV1T"
title: "A later approval's lowering is refused against an earlier binding"
kind: "bug"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/write.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "orchestrator"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T06:44:54.987Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

When two approvals bind one write and the later one has canChange, runtime/internal/engine/write.go checkApprovals compares the input with each approval's own Binding.Input, so a lowering at the later approval fails the earlier approval's check and the write is refused. It fails closed, and the refund example does not reach it because fourEyes has no canChange. Read from the code, not probed. Fix when a plan needs it: compare against the last binding, and require that earlier ones differ only in fields the later approval may change, and only downward.
