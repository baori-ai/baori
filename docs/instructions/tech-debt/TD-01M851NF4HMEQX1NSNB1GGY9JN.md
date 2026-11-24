---
id: "TD-01M851NF4HMEQX1NSNB1GGY9JN"
title: "The AWS driver signs global hosts for us-east-1 only, so aws-cn and aws-us-gov are not supported"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/drivers/aws/call/call.go"
found_in:
  change: "01M850YGNNZ9N8XH5SMDSJYP3V"
  issue: null
  stage: "checks"
found_by: "paqad-development"
session: "d909686f-bff0-4aee-8a01-3bd6d8a08ecf"
created_at: "2026-11-23T20:30:53.977Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The AWS driver signs every request to a service's one global host, such as IAM's `https://iam.amazonaws.com`, for
us-east-1, the region AWS accepts there in its main partition. The aws-cn and aws-us-gov partitions have their own
global IAM hosts that sign for cn-north-1 and us-gov-west-1, and the driver has no partition setting, so a deploy there
is refused by AWS. `TestAGlobalRequestFromAnotherPartitionIsStillSignedForUSEast1Today` in
`runtime/internal/drivers/aws/call/call_internal_test.go` pins today's behaviour.

## Why it matters

A customer whose account is in China or AWS GovCloud cannot deploy with the AWS driver. The call fails closed with
AWS's own refusal and the credentials are never sent to another host.

## Fix

Derive the partition from the customer's region, and give each partition its global host and signing region inside
`runtime/internal/drivers/aws`, with a test per partition.
