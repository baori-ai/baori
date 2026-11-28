---
id: "TD-01M875G0NJ4FDS2CZB4QDSV2WV"
title: "Scoped policy lets its holder mint an admin baori- role (no permissions boundary on CreateRole/PutRolePolicy)"
kind: "debt"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/drivers/aws/driver/policy.go"
  - "runtime/internal/drivers/aws/driver/boundary.go"
  - "runtime/internal/drivers/aws/driver/roles.go"
  - "runtime/internal/drivers/aws/driver/setup.go"
found_in:
  change: "01M86T7BGD1PGDYK8K05FR9XGP"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "34a22eae-47df-41a7-bf49-79bf61f21363"
created_at: "2026-11-24T16:16:18.564Z"
reopened_at: null
issue: null
closed_reason: "Change 01M8GHKMM2QRQEVQD6NTV1MG49 bounds every baori- role with the customer-made baori-boundary policy: ScopedPolicy grants iam:CreateRole, iam:PutRolePolicy, iam:AttachRolePolicy and iam:PutRolePermissionsBoundary on role/baori-* only with StringEquals iam:PermissionsBoundary equal to the boundary ARN, denies iam:DeleteRolePermissionsBoundary and every edit of the boundary policy, and the driver refuses a grant without the condition before any change. Tests: TestAC10 to TestAC13 in runtime/internal/drivers/aws/driver/boundary_test.go, test/sdre-c-acceptance.test.ts."
---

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

## Resolution

The customer creates the boundary policy `baori-boundary` (`driver.BoundaryPolicy`, printed beside the scoped policy):
it allows only what the runtime and scheduler roles hold and denies every IAM action outside `role/baori-*`. The
scoped policy lets the deployer write a baori- role's rights only when the request names that boundary, and denies
removing the boundary or editing the boundary policy, so the deployer can never widen it (INV-4). `CreateLocation`
creates both roles with the boundary, and attaches it with `iam:PutRolePermissionsBoundary` to a role made before it,
naming each role in the log. A grant without the condition, such as the scoped policy granted before this change, is
refused by `VerifyAccess` and `CreateLocation` before anything changes. A rerun after an attach stopped halfway
attaches only the roles still without the boundary.
