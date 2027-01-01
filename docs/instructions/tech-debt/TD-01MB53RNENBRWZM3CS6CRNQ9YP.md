---
id: "TD-01MB53RNENBRWZM3CS6CRNQ9YP"
title: "A hand-over whose invoke fails can wait for the daily sweep"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/cmd/guard/keyedwire/resume_version.go"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T03:54:41.430Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`invoke` in `runtime/cmd/guard/keyedwire/resume_version.go` hands a waiting run to the function version it started on. After the client's own five tries the lease is freed and the run stays `running`. Under `--wakes eventbridge` the guard has no sweep loop, so the run goes on only at the next wake of any kind, the next guard start or the daily sweep: at worst a day later.

Found by reading in the early review of the runtime (minor 1, AC-105). Not run: it needs five refused invokes in a row.

## Why it is not fixed now

The recorded ruling accepts "the next sweep" for a hand-over that fails, and no run is lost or done twice. Each other wake of the environment also resumes it.

## Fix

Arm a one-time continue wake for that run when the hand-over failed, under the run's own wake name, so a second failure keeps one schedule.
