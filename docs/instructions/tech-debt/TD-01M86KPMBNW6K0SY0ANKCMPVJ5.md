---
id: "TD-01M86KPMBNW6K0SY0ANKCMPVJ5"
title: "The base image must be in the customer's own account; sharing one from a Baori account is not supported"
kind: "gap"
severity: "low"
status: "open"
files:
  - "docs/drivers/aws.md"
  - "runtime/internal/drivers/aws/driver/setup.go"
found_in:
  change: "01M86JKPY30HTEEDNZ0ED4J9YA"
  issue: null
  stage: "documentation_sync"
found_by: "orchestrator"
session: "6fc863a2-bb53-416d-afa0-b4f850d0ad35"
created_at: "2026-11-24T11:05:20.948Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The AWS driver creates each function from the base image named by `BAORI_AWS_BASE_IMAGE`, and the customer's rights
let Lambda read it only from an ECR repository in the customer's own account and region. Lambda adds its own pull
statement there through `ecr:SetRepositoryPolicy` on the deployer's behalf. A base image kept in a Baori-owned account
and shared with many customer accounts is not supported: that account's repository policy would have to name every
customer account, and the customer's deployer would also need pull rights across accounts.

## Why it matters

Every customer used to copy the base image into their own repository before the first deploy. Since change
01M8H38H04P9R43F3F1S7BHCNW they no longer copy it by hand: `baori deploy --target aws` builds the project's agent
image FROM the runtime image the deploy pin names, pushes it to the customer's own repository and deploys it by
digest, so the customer's repository holds the agent image Lambda reads. What stays open is narrower: the runtime image
the agent image is built FROM is still pulled from where Baori publishes it, by digest, onto the deploying machine, and
a shared Lambda-readable image in a Baori account is still not supported. A shared image would only matter again if
Baori wanted Lambda to read one image across accounts, which needs a decision on which accounts may read it and how
that list is kept.

## Fix

Decide whether Baori publishes one shared Lambda-readable image (the customer no longer copies the runtime; this is
only the shared-image question). If it does, keep a repository policy that grants
lambda.amazonaws.com read access for the customer accounts Egret knows, document the cross-account rights the deployer
then needs, and prove it with a sandbox run from a second account.
