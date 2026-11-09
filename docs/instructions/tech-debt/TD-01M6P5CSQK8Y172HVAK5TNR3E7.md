---
id: "TD-01M6P5CSQK8Y172HVAK5TNR3E7"
title: "A run whose drive holds its lock misses FR-44's one second, and a late answer to it blocks on the lock"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/expiry.go"
  - "runtime/internal/engine/expiry_stall_test.go"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T15:31:46.012Z"
reopened_at: null
issue: null
closed_reason: "Fixed: the sweep and a late answer set the expiry in the store first and never wait on the run lock. A free run is stopped at once; a busy drive is handed the expired approval by the paused child of its parallel group, which writes approval.expired under the drive's own lock and replays, so the run stops and the siblings still running are cut off; otherwise a goroutine the engine owns retries each second. The run locking is unchanged (D-01M6P4GA0EW37TJKP79TZ045RN). Proofs in runtime/internal/engine/expiry_stall_test.go: TestAC1ASweepStopsARunWhoseDriveIsBusyWithoutWaitingForTheWait (the 7d wait sibling case now stops within the sweep), TestAC2ALateAnswerToARunWhoseDriveIsBusyIsRefusedAtOnceAndStopsIt and TestAnExpiryNobodyCouldTakeIsWrittenOnALaterSecond. An answer that is not late still waits on a busy run's lock."
---

## What

## What

A run whose drive holds its lock is left for a later sweep: `expireIfFree` in `runtime/internal/engine/expiry.go` uses `TryLock` and returns when the lock is taken. So that run's own expiry misses the one second FR-44 states, and waits until the drive lets go.

Reproduced with a 7d wait sibling in a parallel group in live mode: `TestASweepDoesNotWaitOnARunWhoseDriveIsBusy` in `runtime/internal/engine/expiry_stall_test.go`.

From reading, not reproduced: a late answer to such a run blocks on the lock in `refuseLate`, through `expire` and `recordExpiry`. The answer is still refused, since the deadline check is in the store, but the refusal comes back only when the drive lets go.

## Why it is not fixed here

The owner accepted this limit in D-01M6P4GA0EW37TJKP79TZ045RN. The locking stays as it is. Other runs do not stall. A shutdown is bounded, not free of delay: from reading, not reproduced, a late answer blocked on the lock keeps its handler, so `web.Shutdown` in `runtime/cmd/guard/serve.go` waits out the 5 second bound and serve returns an error.

## Follow-up

Expire and refuse a busy run without waiting for its lock.
