---
id: "TD-01M6JTNW0G4HMDRXJ37W92YTBG"
title: "A worker answer with a 3xx status counts as an answer"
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
created_at: "2026-11-04T08:26:45.635Z"
reopened_at: null
issue: null
closed_reason: "Fixed by FR-48: the worker client follows no redirect and a 3xx is no usable answer (5a27e97)."
---

## What

`decode` (runtime/internal/worker/client.go:86-90) treats any status below 400 as an answer. Probed: a 300 or 303 with no Location and the body `{"result":false}` reads as false and skips the approval, and refund sends. The same reading applies on /execute. A redirect with a Location is followed by net/http, so a worker could also send a POST elsewhere (not probed).

## Why it is not a fix for this change
It takes a worker that answers with a redirect status, which design 3.5 does not describe, and no real worker exists yet to say whether one could. Refuse anything outside 2xx as no usable answer and set CheckRedirect to refuse redirects, when the client is next touched.
