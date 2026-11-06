---
id: "TD-01M6NTKRZ1MQTXD0JH29FQ5H6E"
title: "runtime/internal/engine is over the folder limit at 15 source files, under the owner's waiver"
kind: "debt"
severity: "low"
status: "closed"
files:
  - "runtime/internal/engine/engine.go"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T12:23:20.268Z"
reopened_at: null
issue: null
closed_reason: "The engine folder holds 12 source files: pure code moved to engine/scope and engine/check, and files folded into skip.go and kinds.go. The waiver is no longer needed."
---

## What

## What

`runtime/internal/engine` holds 15 source files, over the 12 file limit of RL-382b. The owner waived the rule for this folder in the worker change, up to 15 files. `expiry.go` and `own_check.go` are the two new ones.

## Follow-up

Split the folder by concern: approvals (approval, expiry, own check, failed steps), writes, and the run loop. Do not add a file here before the split.
