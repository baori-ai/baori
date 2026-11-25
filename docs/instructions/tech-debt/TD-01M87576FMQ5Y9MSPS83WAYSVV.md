---
id: "TD-01M87576FMQ5Y9MSPS83WAYSVV"
title: "AWS CLI call and output shapes in scripts/aws-sandbox are unverified against the real CLI"
kind: "gap"
severity: "medium"
status: "closed"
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
closed_reason: "setup retries create-role on Invalid principal for a bounded time, takes --ca-file for the build stages only, signs a cosign bundle (works on cosign 3.1), and teardown deletes the unassigned sandbox virtual MFA device (fix 7 of fix/real-aws-sandbox-faults)"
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

## Found on the first real run, 24 November 2026

Setup ran for real in eu-west-3 (record: `docs/drivers/aws-sandbox-run-2026-11.md`). Three steps failed on real AWS
and needed a workaround:

- `iam create-role sandbox-deployer` failed with `MalformedPolicyDocument: Invalid principal` because the operator user
  created a moment before was still propagating. Running setup again passed. Setup should retry this error for a short
  while.
- `docker buildx build` of `docker/runtime/Dockerfile` fails behind a TLS-inspecting proxy (`dnf install nodejs` and Go
  module downloads see a self-signed chain). The image was built by hand with the proxy's CA added to the golang and
  amazonlinux stages, pushed with the same tag, and setup then skipped its build. Setup has no way to add a CA.
- `cosign sign-blob --use-signing-config=false --tlog-upload=false --output-signature` fails on cosign 3.1 with
  `must specify --bundle with --new-bundle-format`. Adding `--new-bundle-format=false` makes the offline signature
  `imagesig` reads.
