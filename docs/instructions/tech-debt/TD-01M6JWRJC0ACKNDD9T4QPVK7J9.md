---
id: "TD-01M6JWRJC0ACKNDD9T4QPVK7J9"
title: "A gate's outcome in an optional group depends on timing and on whether it was reached"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/group.go"
  - "runtime/internal/engine/step.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T09:03:11.212Z"
reopened_at: null
issue: null
closed_reason: "Fixed by e1eab14 in change 01M6K6D6H9B7D6HW3JH5ZRXY5A (FR-35 to FR-39), withdrawing the timing debt of D-01M6JXJ71FHQZGPMPTPGKEXP2W and the failure-before-gate ruling of D-01M6JZDJH3DKC2PBZFGZ7QAD36: a gate's answer decides in either finishing order, and a gate never reached behind a failure fails the run. Proved by TestAGatesOutcomeInAnOptionalGroupDoesNotDependOnTiming and TestAGateNeverReachedBehindAFailedStepFailsTheRun. Limit: a write already in flight when a sibling fails cannot be called back. In a child with no gate it is sent once, the cancel aborts the request, and the write and run park for a person to settle (TestAWriteInFlightWhenASiblingFailsParksTheRun); in a gate-holding child it completes and the run ends failed (TestAWriteInFlightBehindAGateCompletesWhenASiblingFails). AC-34's wording is true only for the gate-holding arm."
---

## What

## What
A gate cut off by a failing sibling fails the run, a gate that already passed carries on, and a gate never reached carries on. Probed over HTTP with an optional sub-agent holding a parallel of a sub-agent with a gate and a failing read, then a write. Gate true before the read fails: run completed, write sent. Read fails while the healthy gate is in flight: gate failed, run failed, 0 sends. An optional sub-agent with a failing step before the gate: gate asked 0 times, run completed, write sent. So one plan with the same answers ends differently by timing, and a gate behind a failed step is passed over where a cut-off gate fails the run. Merged at runtime/internal/engine/group.go:52, decided at docs/decisions-during-build.md under FR-46.

## Why it is not a fix for this change
It fails closed where it is timing-dependent, no approval is skipped, and FR-46 with D-01M6JTY1Y34QJX3YMGMC2P7176 chose failing the run. The owner accepted timing as debt under D-01M6JXJ71FHQZGPMPTPGKEXP2W, and a failure before a gate under D-01M6JZDJH3DKC2PBZFGZ7QAD36. One option, should this be reopened: do not cancel a gate on a sibling's failure, so its answer always decides.
