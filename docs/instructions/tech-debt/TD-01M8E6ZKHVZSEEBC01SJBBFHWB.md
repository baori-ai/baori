---
id: "TD-01M8E6ZKHVZSEEBC01SJBBFHWB"
title: "baori deploy --target aws installs no connector, so first policy enrolment cannot complete on AWS"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/cmd/deploy/act.go"
found_in:
  change: "01M8DZFD8RPKMQGFRDA1JAXWTV"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "d6cd7b21-78d2-4755-b62d-c4cfa48d91a6"
created_at: "2026-11-27T09:56:59.031Z"
reopened_at: null
issue: null
closed_reason: "Fixed in commit 6e910747: deploy --target aws installs the connector beside the runtime; runtime/cmd/deploy/connector_test.go proves it."
---

## What

baori deploy --target aws installs the runtime only, no connector (runtime/cmd/deploy/act.go pinned: the connector is appended only for target server). With no connector the policy road is not served, so first policy enrolment on AWS cannot complete and deploy ends with first-policy-not-sent. Needed: an AWS connector install beside the runtime, with BAORI_TRUST_POLICY_DIGEST passed.

## Closed (change 01M8GHKMM2QRQEVQD6NTV1MG49)

Commit 6e910747 ("Ship empty deploy pins with a verifying fill tool; connector on AWS") makes `baori deploy --target aws` install the connector beside the runtime, with `BAORI_TRUST_POLICY_DIGEST` passed. `runtime/cmd/deploy/connector_test.go` proves it. Nothing is left to do on this entry.
