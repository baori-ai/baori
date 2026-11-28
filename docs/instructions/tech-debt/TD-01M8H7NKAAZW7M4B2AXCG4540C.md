---
id: "TD-01M8H7NKAAZW7M4B2AXCG4540C"
title: "Rolling back an AWS agent image needs a rebuild; no earlier signature is kept"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "runtime/cmd/deploy/agentimage/check.go"
found_in:
  change: "01M8H38H04P9R43F3F1S7BHCNW"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "7ce4de06-d417-4eea-9dfb-aea80fc3edb4"
created_at: "2026-11-28T14:06:42.980Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

Change 01M8H38H04P9R43F3F1S7BHCNW (chief ruling DEPLOY-ANYWHERE, 28 November 2026) checks the customer signature over
the agent image at deploy time, and keeps no signature for an earlier image. Rolling back means redeploying the
earlier commit, which builds, pushes and signs again (docs/drivers/aws.md says so).

## Fix

Keep the signed payload and signature of each deployed agent image (for example beside the image in the customer's
repository) so `baori deploy --target aws` can redeploy an earlier digest without a rebuild, still checking the
customer signature and the bound runtime digest.
