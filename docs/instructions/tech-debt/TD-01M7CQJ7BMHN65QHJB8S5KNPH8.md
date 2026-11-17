---
id: "TD-01M7CQJ7BMHN65QHJB8S5KNPH8"
title: "Starting a second guard on one spend file settles the other guard's live reservations, so calls count twice"
kind: "bug"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/store/spend/spend.go"
found_in:
  change: "01M7B12G3D2SGPNPD302FMZSTN"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-14T09:52:35.675Z"
reopened_at: null
issue: null
closed_reason: "Closed by ruling R1 and FR-8: each guard marks its reservations with a locked owner file, a starting guard settles only reservations whose owner is gone, and a settle or release for a call already settled is ignored. Proved by TestTD01M7CQJ7BMHNAc18SecondGuardDoesNotDoubleCountSpend (AC-18)."
---

## What

## What

runtime/internal/store/spend/spend.go:232 settleOpen runs in Open for every book. With two guards on one spend file (FR-17, AC-28), a guard that starts or restarts settles the other live guard's open reservations at worst case. When the owning guard later writes its own settle or release for the same call, count() adds the settle again (spend.go:138-152), so the call counts twice. A release cannot undo the worst-case settle.

## Effect

Month totals over-count after any start of a second guard. Budgets fail closed early, refusing legitimate calls. Logged in docs/decisions-during-build.md:1090, no TD.

## Fix direction

Mark each reservation with the book (process) that took it and settle at start only reservations whose owner holds no lock or is gone, or ignore a settle/release for a call already settled.
