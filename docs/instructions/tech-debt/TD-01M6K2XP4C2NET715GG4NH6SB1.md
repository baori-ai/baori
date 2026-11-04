---
id: "TD-01M6K2XP4C2NET715GG4NH6SB1"
title: "Waiting, stopped and the never-ran sentence survive mutation, and a compiled resume test claims more than it proves"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/any_failure_compiled_test.go"
  - "runtime/internal/engine/failed_steps.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T10:50:50.363Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

34 overlay mutants of `failed_steps.go`, `approval.go`, the memory store and `types.go` on 3d49719, run over the engine, server and store packages: 28 killed, 6 survived. Two are equivalent: removing the skipped step's early return, and setting a revision the store overwrites. `hasFailed` without `store.StepRefused` is already in TD-01M6K0YJH715EHA4X6720CHXWB. This item holds the rest:

- `hasFailed` also counting `events.StatusWaiting`: nothing proves a person still waiting in a parallel sibling is no failure. It could only cause a wrong ask.
- `hasFailed` also counting `events.StatusStopped`: a stopped step ends the run, so only a sibling already running in a parallel can read it.
- The `neverRan` sentence replaced by an empty string: no test reads what a person is told about a step that never ran.

Also, `TestAFailureInACompiledSubAgentIsStillKnownAfterAResume` claims more than it proves. Its plan has one approval, asked before the pause, so nothing reads the failures after the resume. The hand-written `TestAFailedStepIsStillKnownAfterAResumeOnANewEngine` does prove the behaviour with a second approval, and so did a compiled two-approval probe.

## Fix

Add a compiled plan with two approvals to the resume test, a parallel case for the waiting status, and an assertion on the sentence.
