---
id: "TD-01M87HTNKK4EHXD9PHTH5VQF41"
title: "Keep the real-AWS front desk and Data API suite runs, and make sandbox names unique per process"
kind: "follow-up"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/drivers/aws/sandbox/sandbox_test.go"
found_in:
  change: null
  issue: null
  stage: null
found_by: "orchestrator"
session: "56293b89-2446-4c00-8fb2-d8013d46aa72"
created_at: "2026-11-24T19:51:50.595Z"
reopened_at: null
issue: null
closed_reason: "the front desk and store conformance suites on real AWS are committed under awssandbox and in the nightly list, drivertest.Run left out with the reason recorded, and sandbox company names carry a random suffix (fix 8 of fix/real-aws-sandbox-faults)"
---

## What

## What

The shared suites ran against real AWS for the first time on 24 November 2026 through temporary `awssandbox` adapter
tests that were not committed: the front desk conformance suite on real DynamoDB passed (90 s), and the store
conformance suite on the real RDS Data API and Aurora passed in full (about 4 minutes per run of the slow half; each
fresh store takes 13 to 15 s to open, since every migration goes through the Data API). The adapters create one
DynamoDB table or one database per test, with the database made and dropped through `rds-data execute-statement` on
the `postgres` database and the store opened with `Endpoint: aws.From(env, region).EndpointFor(dataapi.Service)`.

The run also showed that two sandbox test processes started in the same second can pick the same environment name,
since the sandbox company name carries the time to the second; A1's bucket then failed with S3 409 OperationAborted.

## Fix

Commit the two adapters as `awssandbox` tests (with table and database cleanup) so the nightly run keeps them, add the
driver suite (`drivertest.Run`) the same way, and make the sandbox company name unique per process.
