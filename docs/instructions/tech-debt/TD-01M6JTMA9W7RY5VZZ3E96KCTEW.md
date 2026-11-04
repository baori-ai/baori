---
id: "TD-01M6JTMA9W7RY5VZZ3E96KCTEW"
title: "An approval's shown values are not checked against shows or the proposed write"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/approval.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T08:25:54.736Z"
reopened_at: null
issue: null
closed_reason: null
---

## What
`runApproval` refuses a /map answer that is not an object (runtime/internal/engine/approval.go:30), and does not look at what the object holds. `{"input":{}}` or `{"input":{"other":1}}` with `shows: ["amount"]` asks the person with none of the declared values. Nor are shown values compared with the proposed write: shows may say 140 while proposed says 99999.

## Why it is not a fix for this change
A compiled approval always binds a write (packages/baori/src/compile/binds.ts:37), and then `proposed` carries the write's whole input on approval.requested and on GET /api/approvals, as probed, so the person does see what will be sent. FR-12 asks no more. A hand-written approval with no binds can show nothing, and no write depends on it. Worth closing when the view is built, since it must then show `proposed` and not only `shows`.
