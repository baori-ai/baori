---
id: "TD-01M7RTMKES728NFX6W0BXQD37J"
title: "Only top-level steps split for time; groups must split before the Lambda driver relies on rule 3"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/internal/engine/run.go"
found_in:
  change: "01M7RG64VDNWGRMTKTKCM7GST9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "cfedf89c-df15-49cf-8ac5-eeee3895c3ce"
created_at: "2026-11-19T02:37:12.507Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

Split rule 3 (continue in the next invocation when time runs low) splits only between top-level steps: runSteps checks
the invocation end only when the frame has no prefix. A long group (parallel, forEach or a sub-agent) runs on inside
one invocation however low its time runs, so on a Lambda driver it can be cut off mid-group. Fix before the Lambda
driver relies on rule 3: let groups split at their own step boundaries and resume from the saved children.
