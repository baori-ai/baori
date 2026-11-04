---
id: "TD-01M6JRYS26JQ9SYFSEFX8DYHYK"
title: "In a run with no failure, a skipped approval rests on the worker's condition alone and ties nothing to the amount sent"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/approval.go"
  - "runtime/internal/engine/write.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T07:56:40.379Z"
reopened_at: null
issue: null
closed_reason: "Fixed by 45f9a1b in change 01M6K6D6H9B7D6HW3JH5ZRXY5A (FR-23 to FR-30, FR-40, FR-41): a skip records the digest of the bound write's input, and a write or fallback differing from it is refused. Proved by TestAnInputChangedBetweenASkipAndTheSendIsRefused. Limit: the digest ties the skip to the send and does not prove the false was true, so a false from the worker can still let a large write out with nobody asked. That exposure stays open as TD-01M6KB1M5QFV59YJV1SDW6ZXWX."
---

## What

This now covers a run with no failed step so far, and a false on a group's or sub-agent's own condition, since after a failure a false on an approval's own condition asks the approvers (FR-52, D-01M6K15JPFEF379KNQ0NFN6XQV). In that scope, a skipped approval holds neither its write nor the fallback, and the skip rests only on the worker's /condition answer. `heldTo` passes over a skipped approval (runtime/internal/engine/write.go:132). Probed on ad4e3e2: an approval or its group skipped by `{"result":false}`: `refund` and `refund.manualRefund` each send 99999, run completed. The condition also read the context when the approval was reached, while the write maps its own input later, so nothing ties the amount sent to the amount the condition saw (`.when(c => c.order.total > 100)` with a mapping reading another value).

## Why it is not a fix for this change

FR-12 and FR-32 say a skipped approval lets the write run, and INV-1 says the guard never evaluates user code, so it cannot compute the condition itself. This is a design limit. The malformed answer case is separate and is a fix-now finding of the same review.

## Follow-up

Needs the owner's view: accept the worker's word, or have the compiler require that a conditional approval's `reads` cover what the bound write's mapping reads, so a skip and a send rest on the same values.
