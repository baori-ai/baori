---
id: "TD-01M89KMZY6HVWTKS0RRNAEDSKZ"
title: "The sandbox harness policy lacks the DynamoDB item rights the front desk suite needs"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "scripts/aws-sandbox/policies.mjs"
found_in:
  change: null
  issue: null
  stage: null
found_by: "orchestrator"
session: "56293b89-2446-4c00-8fb2-d8013d46aa72"
created_at: "2026-11-25T15:02:10.564Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

On real AWS on 25 November 2026 (`main` at 9e4bd8a6), `TestSandboxFrontDeskConformance` run as `sandbox-deployer`
failed in every case with `AccessDeniedException` on `dynamodb:PutItem`, `GetItem` and `UpdateItem`, and its cleanup
could not drop the tables it made (`dynamodb:DeleteTable`). The deployer holds `Needed()`, which has no item rights,
and the harness-only policy `harnessPolicy` in `scripts/aws-sandbox/policies.mjs` grants the Data API, the cluster's
secret, the account settings and the function address, but nothing on DynamoDB items. The suite left 11
`baori-sandbox-desk-*` tables behind, which were deleted by hand.

## Fix

Add to `harnessPolicy` the item rights the front desk suite uses and `dynamodb:DeleteTable`, scoped to
`arn:aws:dynamodb:<region>:<account>:table/baori-sandbox-desk-*`, with a test of the statement, and run the suite as
the deployer again.
