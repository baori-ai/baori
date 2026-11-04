---
id: "TD-01M6JTMAV3TP0G5V35FKDCWHXS"
title: "The worker client reads a status below 400 as an answer and follows redirects"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "runtime/internal/worker/client.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T08:25:55.286Z"
reopened_at: "2026-11-04T08:26:28.606Z"
issue: null
closed_reason: "Replaced by a corrected item: this body stated something about the worker or later work that was not verified."
---

## What
`decode` (runtime/internal/worker/client.go:86-90) treats any status below 400 as an answer. A 300 or 303 with no Location and the body `{"result":false}` reads as false and skips the approval, and the same status on /execute reads as an answer. A redirect with a Location is followed by net/http, so a worker could also send a POST elsewhere.

## Why it is not a fix for this change
The worker is local and trusted, the design has it answer 200, and no real worker redirects. Refuse anything outside 2xx as no usable answer, and set CheckRedirect to refuse redirects, when the client is next touched.
