---
id: "TD-01M6SJG01S34A65MMJ06SDG12B"
title: "baori dev does not watch source files"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/baori/src/cli/dev/landed-plans.ts"
found_in:
  change: "01M6SA4J054A0YTSTVKN5Q7YD9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "620df404-ef12-466d-a085-ae73f6a2d49a"
created_at: "2026-11-06T23:18:25.568Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

A rebuild lands only when baori build writes the plans. File watching on source in dev stays later work, as the owner's spec round left it.
