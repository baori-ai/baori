---
id: "TD-01M7Q6DE5G3JCN7B4R3S1HJD7Y"
title: "Guard wake and serve can drive one run at once, as run locks are per process"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/cmd/guard/wake.go"
  - "runtime/internal/engine/expiry.go"
found_in:
  change: "01M7Q30BH1NRF4DB1YE7SKVAWK"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-18T11:24:31.763Z"
reopened_at: null
issue: null
closed_reason: "Change 01M7Q85NN9S2J65NVHKXS7M45C: each run's lock takes its store lease (runlock Leases), so a wake and serve on one store never drive one run at once; proven by TestAC119TwoGuardsNeverDriveOneRunWhileItsLeaseIsLive and TestAC119ALapsedLeaseOfADeadGuardIsTakenOverAndTheOldHolderStopsWriting."
---

## What

## What

Under --wakes eventbridge a guard wake process can drive a run that a serve process on the same database is also driving. Run locks (engine.runs) and the hand-off listeners (expiry.go handOff) are per process, so in the wake process writeIfFree always finds the run's lock free: it writes the expiry or nudge and calls resume, which drives the run, while serve may still hold a busy drive of that run (a parallel group whose sibling still works, or a run it is resuming after an answer). Proofs AC-83/AC-89 run with serve stopped only.

## Fix

Take a cross-process lease on a run before driving it (a store-level claim keyed by run id, like ClaimRepeat), or have guard wake write only the store compare-and-set and leave resuming to the guard that owns the run.
