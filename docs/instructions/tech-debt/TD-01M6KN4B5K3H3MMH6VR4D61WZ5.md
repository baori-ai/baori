---
id: "TD-01M6KN4B5K3H3MMH6VR4D61WZ5"
title: "Refund streams take inputs and reads from the stub, not the plan"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/fixture_test.go"
  - "runtime/internal/engine/refund_test.go"
found_in:
  change: "01M6KHPKVJMJV8DGJH9626JXXV"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "0af1cc99-9f87-4604-860b-168919d34330"
created_at: "2026-11-04T16:09:02.882Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The refund streams in runtime/internal/engine/testdata/refund-streams are compared with a real engine run, but every input and read in them is written by the stub in fixture_test.go, not taken from the plan. Review of the refund agent change changed the fraud step's `reads` in a copy of plan.json to `customer.id`: TestEveryRefundRunStaysIdenticalEventForEvent and the AC-9 Go test both stayed green. Changing a title in the plan does fail the stream test, so ids, titles and order are bound and wiring is not. `scriptFraud` also hard-codes `total: 140`, so the streams at order totals 40 and 1200 record a fraud input of 140. That constant predates the refund agent change as `amount: 140`, but the field now claims to be the order total.

## Why it matters

Nothing connects the compiled wiring to a run. The TypeScript tests pin the plan's reads and the Go tests pin the engine, and the stub stands between them with hand-copied values.

## Fix

Have the stub read inputs and reads from the plan's step, or add a Go test that compares the stub's reads with plan.json. Derive the fraud total from the order, and regenerate the streams in the same change.
