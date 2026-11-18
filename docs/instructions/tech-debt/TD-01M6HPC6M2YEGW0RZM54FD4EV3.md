---
id: "TD-01M6HPC6M2YEGW0RZM54FD4EV3"
title: "POST /api/events blocks behind any run being driven"
kind: "bug"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/run.go"
  - "runtime/internal/engine/wait.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "orchestrator"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-03T21:52:20.091Z"
reopened_at: null
issue: null
closed_reason: "Closed by FR-16 group: a delivery reads saved results without the drive lock and takes it only when a step waits for the event, and an answer beside a driven run is recorded once the drive lets go. Proved by TestTD01M6HPC6M2YEAC39EventsAreNotBlockedByADrivenRun (AC-39) under -race."
---

## What

Engine.drive holds the run lock for the whole drive (engine/run.go:72), and Deliver with no run id visits every running run and takes that lock (engine/wait.go:108). Probe: with a live-mode run in a 10m wait, Deliver of an unrelated event was still blocked after 3s. POST /api/events hangs for as long as any run is mid-drive, and ignores the request context. Answer on a run with a long sibling in a parallel group blocks the same way (engine/answer.go:33). Fakes mode caps waits at 2s, so it matters first in live mode. Fix: read saved results without the drive lock and take it only when a waiting step was found, or release the lock across waits.
