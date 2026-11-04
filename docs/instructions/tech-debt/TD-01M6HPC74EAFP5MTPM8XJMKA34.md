---
id: "TD-01M6HPC74EAFP5MTPM8XJMKA34"
title: "Approvals of ended runs stay answerable; events after RUN_FINISHED keep the stream open"
kind: "bug"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/answer.go"
  - "runtime/internal/server/sse.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "orchestrator"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-03T21:52:20.615Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

A parallel group that fails while a sibling approval waits leaves that approval pending in the store after the run ended: GET /api/approvals still lists it and it can be answered. Engine.Answer then appends approval.answered after RUN_FINISHED (engine/answer.go recordAnswer; asserted only for status by TestARunThatFinishedStaysFinishedWhenAnotherApprovalIsAnswered, engine/resume_test.go:116). server/sse.go:100 assigns `ended` per event, so a replay batch whose RUN_FINISHED is not last never ends the stream, against FR-24. Fix: `ended = ended || ...` in sse.go, and refuse an answer for a run in a final status.
