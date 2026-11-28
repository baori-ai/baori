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

## Stays open (change 01M8GHKMM2QRQEVQD6NTV1MG49)

Cited at decisions:2004 (Q-B2-c) and decisions:2019 of `docs/decisions-during-build.md`. In plain words, the exposure: a run splits for time only between top-level steps. A group (parallel, forEach or sub-agent) that is still running when the time left runs out is not split; if the invocation ends inside it, the next invocation resumes the run from the record and the group repeats the work it had not yet saved. Tools with side effects rely on their idempotency key so a repeat is not a second effect. No engine code changes in this change (`engine/run.go`, `engine/group.go` and `engine/split` are untouched).
