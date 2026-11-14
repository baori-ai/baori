---
id: "TD-01M75WA8BMMABQ66B0V5DMB5M1"
title: "Repeat records live in guard memory only"
kind: "debt"
severity: "medium"
status: "closed"
files: []
found_in:
  change: "01M75RJ5T9SBM8QM2XC7J82AEV"
  issue: null
  stage: "checks"
found_by: "paqad-development"
session: "d664bbb0-4aab-42a3-8385-e891e464d907"
created_at: "2026-11-11T18:00:56.410Z"
reopened_at: null
issue: null
closed_reason: "Repeat keys are claimed on the store with an insert-if-absent pending record before the run starts, the run id filled in after and the claim let go on a failed start, so two guards on one store never both start a key; the other gets 409 with a sentence, and a store that does not answer gives 503 (hardening sweep 2, FR-15, FR-18). Tests: TestTD01M75WA8BM* in runtime/internal/door/shared_test.go and conformance check 22 and 23, run on real Postgres by the opt-in suite."
---

## What

Idempotency-Key and webhook delivery id records sit in the memory store (runtime/internal/store/memory/repeat.go): a restart forgets them and two guards do not share them, so a retry after a restart can start a second run. A durable store takes them over through the Store interface.

## Closed by hardening sweep 2 (14 November 2026)

`door.Repeats.Once` claims the key with `Store.ClaimRepeat`, an insert-if-absent pending record, starts the run, then saves its id; a failed start calls `ForgetRepeat`. A second guard meeting a pending claim gets 409 with a sentence. Proofs: `TestTD01M75WA8BMAc25...`, `Ac26`, `Ac29` and `Ac30` in `runtime/internal/door/shared_test.go` and `runtime/cmd/guard/store_test.go`, and conformance checks 22 and 23 on memory, embedded and Postgres.
