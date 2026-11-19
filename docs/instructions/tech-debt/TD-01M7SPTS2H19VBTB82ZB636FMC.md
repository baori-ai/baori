---
id: "TD-01M7SPTS2H19VBTB82ZB636FMC"
title: "Erasure does not yet reach ticket checks and short answers on the front desk"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/store/frontdesk/cards.go"
found_in:
  change: "01M7SDBKYCKCMDCRE2N459BAF0"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "a3408c4e-29f6-489c-a98a-26cbfeb1a09e"
created_at: "2026-11-19T10:49:54.995Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

B22 (section 7): `subject:erase` removes a tagged run's status card and approval copy from the front desk with its record, as before. Ticket checks are keyed by the parked step's id and hold only a digest of the answer, and short answers are not yet keyed to a run, so neither is reached by run. A ticket check expires with its window.

## Next

Key ticket checks and short answers so they can be found by run, delete them in the store's `EraseContent`, and count them in the report.
