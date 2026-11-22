---
id: "TD-01M80CEXNXVWV4EV8KP4B9Z06P"
title: "O3: DynamoDB expiry lag not yet measured on real AWS"
kind: "gap"
severity: "low"
status: "open"
files:
  - "docs/drivers/aws.md"
found_in:
  change: "01M804BX743JSRJZK9P7MTRT0E"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "a0f290ea-41e0-4ca7-a3f9-a49f85535c2e"
created_at: "2026-11-22T01:03:21.753Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

How long DynamoDB takes to remove an expired item (O3) has not been measured on AWS. The measure is built:
`TestSandboxDynamoTTLLag` (build tag awssandbox, item A6 of docs/drivers/aws.md) writes three items that expire a
minute later, polls every minute until the sweep removes each one, prints each lag in seconds and passes only when
every item is gone within 48 hours and the desk never returned an item at or after its expiry. A dry run on the Floci
emulator passed with a largest lag of 60 seconds, which is the emulator's sweep, not AWS's. The ruling is
D-01M80CBH4J09MYD2MRJ2XPSC8W.

## Why it matters

The number tells an operator how long expired items occupy the table. It decides nothing about correctness: the desk
checks each item's own expiry on every read (TestExpiredButUnsweptItemsAreAbsent).

## Fix

An owner with an AWS sandbox account runs
`go test -tags awssandbox -timeout 49h -run TestSandboxDynamoTTLLag ./internal/drivers/aws/sandbox/` and puts the
number in docs/drivers/aws.md (A6) and in row O3 of docs/design/remaining-build.md.
