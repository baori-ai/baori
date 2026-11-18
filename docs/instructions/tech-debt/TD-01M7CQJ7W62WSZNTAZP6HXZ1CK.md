---
id: "TD-01M7CQJ7W62WSZNTAZP6HXZ1CK"
title: "A pending repeat claim left by a crashed start blocks its key with 409 for the whole 72h window"
kind: "bug"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/door/repeat.go"
  - "runtime/internal/store/sqlstore/extras.go"
found_in:
  change: "01M7B12G3D2SGPNPD302FMZSTN"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-14T09:52:36.206Z"
reopened_at: null
issue: null
closed_reason: "Fixed in change 01M7MPMBCM2785WXAR4ZGSHGY9 group 2 under ruling R1: a pending claim holds its key for a 30 second lease, SaveRepeat replaces it with the full window, and a claim past its lease is taken over; the idempotency README states the crash case. Proved by TestTD01M7CQJ7W62AC17CrashedPendingClaimTakenOverAfterLease (AC-17) in runtime/internal/door/lease_test.go and store suite check 26, crashed-pending-claim-taken-over-after-lease, on every store."
---

## What

## What

runtime/internal/store/sqlstore/extras.go:133 ClaimRepeat inserts the pending claim (run_id '') with the key's full window (72h by default, door/repeat.go RepeatWindow). If the guard dies between the claim and SaveRepeat, or SaveRepeat fails after the run started, every retry of that key answers 409 Pending until the window ends.

## Effect

A crashed start blocks the caller's idempotency key for up to 3 days and the write never runs; docs/instructions/idempotency/README.md says 409 lasts only until the first run has started. Logged in docs/decisions-during-build.md:1088, no TD.

## Fix direction

Give a pending claim a short lease (seconds), renewed or replaced by SaveRepeat, and let a claim past its lease be taken over; document the crash case in the idempotency README.
