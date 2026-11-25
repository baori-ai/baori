---
id: "TD-01M89KN0D8HCX792GX3HDX5YEK"
title: "The sandbox sweep skips the tables the front desk suite makes for itself"
kind: "gap"
severity: "low"
status: "open"
files:
  - "scripts/aws-sandbox/sweep.mjs"
found_in:
  change: null
  issue: null
  stage: null
found_by: "orchestrator"
session: "56293b89-2446-4c00-8fb2-d8013d46aa72"
created_at: "2026-11-25T15:02:11.062Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`node scripts/aws-sandbox.mjs sweep` deletes the data of finished sandbox environments (found by their function), so
it never looks at tables a suite makes for itself. On 25 November 2026 it left the 11 `baori-sandbox-desk-*` tables
`TestSandboxFrontDeskConformance` could not drop, although they carry the tag `baori:sandbox=nightly`.

## Fix

Have the sweep also delete tagged `baori-sandbox-desk-*` tables (and any other per-test resource a committed suite
makes) older than `--min-age`, with the sweeper's rights covering them, and a test on the fake runner.
