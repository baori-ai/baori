---
id: "TD-01M8773VEPMTDFT2ZDZ8CQ8TYV"
title: "Sign-in page limiter keys on the connection only, so all function address callers share one bucket"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "runtime/internal/signin/routes.go"
found_in:
  change: "01M86T80SPT1H2DZZY4NWBJCTG"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "065a87a8-01e8-46a6-bc2e-ceeb163a3fa8"
created_at: "2026-11-24T16:44:37.086Z"
reopened_at: null
issue: null
closed_reason: "Fixed in the same change: the sign-in page limiter counts a caller the proxy names under its own address (internal/signin source, TestEachCallerAProxyNamesIsCountedUnderItsOwnAddress)"
---

## What

The hosted sign-in pages limit attempts per `source(r)` in runtime/internal/signin/routes.go:53, which reads only
`r.RemoteAddr`. Through the Lambda function address every caller arrives on the loopback, so all of them share one
127.0.0.1 bucket for the sign-in pages: one caller can exhaust it and lock the others out for a minute. The ticket and
callback throttles and the door already use `proxied.Caller` (server/protect.go addressOf). Fix: key the sign-in
limiter on `proxied.Caller(r)` when named, else the connection address. Not part of A8 (FR-7 names ticket and
callback attempts only); IAM-signed callers rarely open sign-in pages, so the impact is low today.
