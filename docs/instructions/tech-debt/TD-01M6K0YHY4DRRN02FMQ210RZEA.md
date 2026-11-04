---
id: "TD-01M6K0YHY4DRRN02FMQ210RZEA"
title: "GET /api/approvals does not show the failed steps behind a request"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "runtime/internal/server/approvals.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T10:16:21.685Z"
reopened_at: null
issue: null
closed_reason: "Fixed by 3d49719: GET /api/approvals and the answer response carry failedSteps (D-01M6K15JPFEF379KNQ0NFN6XQV)"
---

## What

`GET /api/approvals` shows no failed steps for an approval asked over a failed step: runtime/internal/server/approvals.go:10 lists the store's approvals, whose `shows` hold `amount` and `orderId` only. The failed steps are on the `approval.requested` event and in the outbox message, which is where design 4.4 step 3 puts a request, so this is not ruled a spec fault under FR-52. A person who answers from the API alone, which any answer needs for its `revision`, is asked with no sign of why. Decide whether the listing should carry them, outside what the person approves and outside the digest.
