---
id: "TD-01M8KYM9CZNSBP5R9NCWZ9PBK5"
title: "On fakes a withdraw of every sign-in still deletes the rows, so those people run as never signed in"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/signin/withdraw.go"
found_in:
  change: "01M8KW7PDSJQEJRMSQZ3QBXH77"
  issue: null
  stage: "development"
found_by: "orchestrator"
session: "cacb5d7a-1b9b-4f61-86f9-7b858464ed61"
created_at: "2026-11-29T15:26:26.167Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

On fakes, withdrawing one person's sign-in keeps the row marked needs-sign-in, so the next run that needs that person is refused (F9 of the Meeting Follow-up play). Withdrawing every sign-in on a connection (`WithdrawAll`, used when a connection is removed or a tenant is erased) still deletes the rows. After that, on fakes, the people run as if they never signed in, and their runs carry on.

The High Table chief kept this on purpose for change 01M8KW7PDSJQEJRMSQZ3QBXH77: removing a connection and erasing a tenant must delete the data. Today's behaviour is pinned by the signin tests that name AC-21.

Fix when it matters: on fakes, have a withdraw-all of a connection that still exists mark each row needs-sign-in, and keep deleting on connection removal and tenant erasure.
