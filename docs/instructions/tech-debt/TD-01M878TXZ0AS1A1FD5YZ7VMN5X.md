---
id: "TD-01M878TXZ0AS1A1FD5YZ7VMN5X"
title: "Two AWS driver docs fail the format check on main"
kind: "debt"
severity: "low"
status: "open"
files:
  - "docs/drivers/aws-sandbox-run-2026-11.md"
  - "docs/drivers/aws.md"
found_in:
  change: null
  issue: null
  stage: null
found_by: "orchestrator"
session: "065a87a8-01e8-46a6-bc2e-ceeb163a3fa8"
created_at: "2026-11-24T17:14:41.931Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`npm run format:check` (`prettier . --check`) fails on main for `docs/drivers/aws.md` and
`docs/drivers/aws-sandbox-run-2026-11.md`: about 80 lines, mostly table alignment. The A8 change left them as they are,
on the owner's ruling of 24 November 2026, because four parallel AWS driver sessions edit those files and a reflow
would conflict with each of them.

## Fix

Once the parallel AWS PRs have merged, run `npx prettier --write` on the two files in a commit of their own.
