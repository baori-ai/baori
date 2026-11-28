---
id: "TD-01M89KMZY6HVWTKS0RRNAEDSKZ"
title: "The sandbox harness policy lacks the DynamoDB item rights the front desk suite needs"
kind: "gap"
severity: "medium"
status: "closed"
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
closed_reason: "Closed in code by change 01M8H38H04P9R43F3F1S7BHCNW (LW-11, AC-31): harnessPolicy now has the SandboxDeskItems statement. The real-AWS rerun as sandbox-deployer after re-running setup is an owner step and is not done."
---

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

## Resolution

`harnessPolicy` gains the `SandboxDeskItems` statement: exactly `dynamodb:PutItem`, `GetItem`, `UpdateItem` and
`DeleteTable` on `arn:aws:dynamodb:<region>:<account>:table/baori-sandbox-desk-*`, proved by
`test/aws-sandbox-harness-policy.test.ts` (AC-31, LW-11). The spec fixes the four rights, so `DescribeTable` is not
added; the desk driver also calls `DescribeTable` and `DescribeTimeToLive` (`runtime/internal/drivers/aws/frontdesk/dynamo.go`),
which the deployer's `Needed()` policy must cover. Checked on 28 November 2026: `Needed()` in
`runtime/internal/drivers/aws/driver/setup.go` holds `dynamodb:DescribeTable` but not `dynamodb:DescribeTimeToLive`
(it holds `UpdateTimeToLive`), and the harness statement holds neither, so the real-AWS rerun may still be refused
`DescribeTimeToLive`; if it is, add that one right to `Needed()` in its own change. Owner step left: re-run `setup` to refresh the policy, then run
`TestSandboxFrontDeskConformance` as the deployer on real AWS and confirm no `AccessDeniedException`.
