---
id: "TD-01M97XN2459AMFBEF7GPF6B867"
title: "A guard that stops right after a run completes can leave it without RUN_FINISHED"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/cmd/guard/slow_ticket_test.go"
  - "runtime/internal/engine/run.go"
found_in:
  change: "01M92EK0BF0MDCRCG9YAHYWHF3"
  issue: null
  stage: null
found_by: "orchestrator"
session: "86a4d8f4-0e60-47e6-bf80-f15533be6d7a"
created_at: "2026-12-07T09:34:11.511Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

`endWithOutcome` in `runtime/internal/engine/run.go` saves the run's final status (completed, stopped or failed) and only then appends the RUN_FINISHED event. A guard that exits between the two writes, as on SIGINT, leaves a run that reads completed with no RUN_FINISHED in its stream.

## How it showed

CI run 47770031025 (tooling shard 3, 7 December 2026) failed `TestAC114ARunParkedOnASlowToolIsFinishedByAFreshGuardProcessFromItsTicket`: the test stopped the guard as soon as the run read completed, and the last stored event was STEP_FINISHED. By the owner's ruling D-01M97PTK2AH4YTCFH8NMTQP7NW the test now reads the event stream to its end before it stops the guard; the gap itself is left here.

## Fix to consider

On SIGINT, let the guard finish writing the end of any run it is closing before it exits, with a test that interrupts a guard between the two writes.
