---
id: "TD-01M6HPC6442RSCZHFHGAGKVQT6"
title: "Worker client's 30s timeout caps longer step timeouts"
kind: "follow-up"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/worker/client.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "orchestrator"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-03T21:52:19.582Z"
reopened_at: null
issue: null
closed_reason: "Closed by change 01M7D0XX05ZQK2KE6068BS0NDH: the worker client follows the step's deadline and cuts at 30s only when there is none. Tests: TestAC9AWorkerAnsweringAt45sUnderA60sStepFinishesAndNoDeadlineStillCutsAt30s."
---

## What

runtime/internal/worker/client.go:17 and :29 put a 30s http.Client.Timeout on every worker call, so a step whose plan declares a longer timeout (engine/step.go:265 withStepTimeout) is silently cut at 30s. For a write that is worse than a read: a call that would have answered at 45s becomes unknown (engine/write.go afterError), then a same-id retry or a parked run waiting for a person. No step in the refund example exceeds 10s, so it is kept for this slice. Fix: drop Client.Timeout and apply callTimeout through context only when the caller's context has no deadline, so FR-29's "every call has a timeout" still holds.

## Rating

Once re-rated as follow-up (feature) by the hardening sweep 2 re-triage on 14 November 2026 (FR-26): this is a feature still to build, not hardening debt. It stays open, with its severity unchanged.
