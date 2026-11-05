---
id: "TD-01M6KB1M5QFV59YJV1SDW6ZXWX"
title: "A false from the worker's condition is trusted, so a large write can go out with nobody asked"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/approval.go"
found_in:
  change: "01M6K6D6H9B7D6HW3JH5ZRXY5A"
  issue: null
  stage: "review"
found_by: "documentation_sync"
session: "b4bd0dcb-8d47-4b58-905c-271b5460c017"
created_at: "2026-11-04T13:12:48.038Z"
reopened_at: null
issue: null
closed_reason: "A false no longer skips alone, and with an upper-line check no number in the bound write may cross the line. After a skip, a number of a fallback's own that crosses that line stops the send with a stated failure. Not caught, and moved to one new tech-debt entry: conditions with no upper line (===, <, a bare boolean), an amount held as text, another order id or recipient, a number under the line, a lying tool result, an approval with a condition and no binds whose skip lets a later write send 99999, and a second write the approval does not bind sending 99999 after the skip."
---

## What

## What

The guard never evaluates user code (INV-1), so a false from `POST /condition` is the worker's word. A skip-time digest ties the skip to the send: what goes out must be what the skip recorded (`TestAnInputChangedBetweenASkipAndTheSendIsRefused`). It does not prove the false was true. A worker that answers false falsely, in a run with no failed step, still lets a large write out with nobody asked: a 99999 EUR refund whose condition answers false sends 99999 once the mapping agrees at the skip and the send.

## Why it is not a fix for this change

The owner ruled on it in change 01M6K6D6H9B7D6HW3JH5ZRXY5A: close TD-01M6JRYS26JQ9SYFSEFX8DYHYK with the limit stated, and carry the trust under its own entry. Requiring an approval's condition to cover every value sent was rejected, since it refuses the refund example. The real worker is out of scope.

## Follow-up

Revisit with the real worker, whose coercion of a condition's value to a boolean and whose isolation decide how far its word can be trusted.
