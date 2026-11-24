---
id: "TD-01M875G0NJ4FDS2CZB4QDSV2WV"
title: "Scoped policy lets its holder mint an admin baori- role (no permissions boundary on CreateRole/PutRolePolicy)"
kind: "debt"
severity: "medium"
status: "open"
files:
  - "runtime/internal/drivers/aws/driver/policy.go"
found_in:
  change: "01M86T7BGD1PGDYK8K05FR9XGP"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "34a22eae-47df-41a7-bf49-79bf61f21363"
created_at: "2026-11-24T16:16:18.564Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The scoped policy (driver.ScopedPolicy, generated from Needed()) grants iam:CreateRole and iam:PutRolePolicy on
arn:aws:iam::<account>:role/baori-* and iam:PassRole on the same roles to Lambda and the scheduler. A holder can
create a baori- role with any trust policy and any inline policy (for example Action "*"), then pass it to a Lambda
function it creates, which is a path to an administrator in the account. docs/drivers/aws.md already names this path;
naming the deployer outside baori-* only stops it rewriting its own policy.

## Why deferred

Narrowing it needs a driver change (an iam:PermissionsBoundary condition on CreateRole/PutRolePolicy, and the driver
attaching that boundary to the roles CreateLocation makes), which is outside this change (Needed() and setup.go are
frozen by FR-1).

## Suggested fix

Have CreateLocation create its roles with a permissions boundary policy and add a StringEquals iam:PermissionsBoundary
condition to the BaoriRoles statement in ScopedPolicy, with a test.
