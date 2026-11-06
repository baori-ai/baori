---
id: "TD-01M6PX4R54R260BG8MQ1N4SFVZ"
title: "The compiler gives no warning for a parallel approval beside an unbound write"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/baori/src/compile/compile-agent.ts"
  - "runtime/internal/engine/skip_hold.go"
found_in:
  change: "01M6PK1RMJMKXPXG5DJE1J9EYT"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "4190822f-71a1-48f8-a070-73b2810f16b5"
created_at: "2026-11-05T22:26:48.075Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The compiler gives no warning for a parallel group holding an approval and a write that approval does not bind. Such a plan compiles clean and fails only at run time, with `approval.refused` and 0 sends.

## Follow-up

Warn at compile time, in `compileWithWarnings`.
