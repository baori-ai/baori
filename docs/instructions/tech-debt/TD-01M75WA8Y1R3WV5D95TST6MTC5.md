---
id: "TD-01M75WA8Y1R3WV5D95TST6MTC5"
title: "Rate limit buckets live in guard memory only"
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
created_at: "2026-11-11T18:00:56.999Z"
reopened_at: null
issue: null
closed_reason: "Rate limit buckets live behind the Store interface; taking a token is one transaction, the embedded and Postgres stores gain a buckets table as schema version 4 with a down path, so two guards on one store admit one burst and a restart does not refill a bucket (hardening sweep 2, FR-16). Tests: TestTD01M75WA8Y1* in runtime/internal/door/shared_test.go, runtime/internal/store/embedded/down_test.go and conformance check 24 and 25."
---

## What

The token buckets (runtime/internal/door/limit.go) are per guard process: a restart refills every bucket and two guards each admit the full burst.

## Closed by hardening sweep 2 (14 November 2026)

`door.Limiter` asks `Store.TakeToken`, one transaction on the embedded and Postgres stores over the `buckets` table of schema version 4, which `StepDown` removes. Proofs: `TestTD01M75WA8Y1Ac26Ac27...` and `Ac29` in `runtime/internal/door/shared_test.go`, `Ac31` in `runtime/internal/store/embedded/down_test.go`, and conformance checks 24 and 25.
