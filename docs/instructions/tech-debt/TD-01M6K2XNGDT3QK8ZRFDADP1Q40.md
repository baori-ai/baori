---
id: "TD-01M6K2XNGDT3QK8ZRFDADP1Q40"
title: "A failure in a parallel sibling asks or skips an approval by timing alone"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/failed_steps.go"
  - "runtime/internal/engine/group.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T10:50:49.725Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

FR-52 asks about failures "so far", and a parallel group makes that depend on timing. Compiled shape: `.parallel('g', [step(Screen).optional(), step(Hold)])`, where the sub-agent `Hold` holds an approval with a condition and its bound write. With the same input and the same screen failure, on a scratch worker running the flow's own functions:

- screen answering at once or 300 ms later, the approval's false arrives first: `approval.skipped`, the write sent, run completed.
- the sub-agent's first step 200 ms slower than the screen failure: the approval is asked and lists `g.screen`.

## Why it is not a fix-now

The false is real. The compiler gives every parallel entry the context from before the group, so the condition cannot read the sibling, and at that moment no step in the run had failed. No person's approval was bypassed.

## Choice for the owner

Keep "so far" as written, or have a parallel group wait for its siblings before trusting a false inside it, which delays every approval in a parallel sub-agent.
