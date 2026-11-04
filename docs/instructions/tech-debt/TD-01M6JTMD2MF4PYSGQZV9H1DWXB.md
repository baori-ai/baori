---
id: "TD-01M6JTMD2MF4PYSGQZV9H1DWXB"
title: "A plain write is sent when /map answers with no object input"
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
created_at: "2026-11-04T08:25:57.575Z"
reopened_at: "2026-11-04T08:26:29.736Z"
issue: null
closed_reason: "Replaced by a corrected item: this body stated something about the worker or later work that was not verified."
---

## What
A /map answer of `{}` or `{"input":null}` on a plain write sends the write with no input, because `mapInput` (runtime/internal/engine/step.go:132) takes any object: probed, step done, one send, run completed. `{"input":"x"}` is sent as well. A bound write is refused, since `bind.Check` needs an object.

## Why it is not a fix for this change
A write with no approval is not held to any input, and a tool with no input is legal, so the guard cannot refuse this without reading the tool's input schema. The worker validates input against the tool's schema before the body runs. Close it when the plan's `input` schema is checked on the guard side, next to TD-01M6JRYRFMDWE5VN697PN44EF3.
