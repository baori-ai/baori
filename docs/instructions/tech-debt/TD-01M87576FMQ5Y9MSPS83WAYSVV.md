---
id: "TD-01M87576FMQ5Y9MSPS83WAYSVV"
title: "AWS CLI call and output shapes in scripts/aws-sandbox are unverified against the real CLI"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "scripts/aws-sandbox/discover.mjs"
found_in:
  change: "01M86T7BGD1PGDYK8K05FR9XGP"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "34a22eae-47df-41a7-bf49-79bf61f21363"
created_at: "2026-11-24T16:11:29.606Z"
reopened_at: null
issue: null
closed_reason: null
---

## What


The `aws` argument lists and the JSON shapes the scripts parse (for example `MFADevices`, `AccessKeyMetadata`, policy
versions, bucket listings, `ce update-cost-allocation-tags-status`) were written from the AWS documentation and are
checked only against a fake runner. A wrong flag or field fails only on real AWS.

An interrupted teardown can also leave a gap: `clearUser` in `scripts/aws-sandbox/kinds.mjs` deactivates each MFA
device listed on the operator user and then deletes the virtual one. If teardown stops between the two, or after the
user is deleted, the device is deactivated but not deleted, and no later run finds it: `list-mfa-devices` lists only
devices assigned to the user, and neither teardown nor the sweep lists unassigned virtual MFA devices. Delete it by
hand (`aws iam list-virtual-mfa-devices --assignment-status Unassigned`, then `delete-virtual-mfa-device`) until
teardown does.
