---
id: "TD-01MB53RTXKXW99WB28DFJNX8M6"
title: "A run told of a ticket answer or a timer while its read fails waits on"
kind: "bug"
severity: "medium"
status: "open"
files:
  - "runtime/internal/wakes/handle.go"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T03:54:47.029Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

A run that waits for a ticket answer or a timer is told of it when the delivery wakes it. When the read of the run fails at that moment, the delivery is recorded as done and the run waits with nothing left to wait for. The sweep resumes runs whose lease lapsed and, since this change, runs whose approval was answered; it does not look at answered tickets or timers that have passed.

Found while fixing the same fault for approvals (AC-105). It is older than this branch.

## Why it is not fixed now

It needs a failed read of the run database in the moment of the delivery. The fix is a second listing in every store (`runtime/internal/store`), as `AnsweredApprovals` is for approvals, with its conformance suite.

## Fix

List the waits that are over and whose run still waits, in each store, and resume them in the same sweep.
