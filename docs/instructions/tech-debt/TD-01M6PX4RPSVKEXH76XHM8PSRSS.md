---
id: "TD-01M6PX4RPSVKEXH76XHM8PSRSS"
title: "CLI tests may leak baori-* temporary folders in TMPDIR"
kind: "bug"
severity: "low"
status: "open"
files:
  - "packages/baori/src/cli/guard-process.ts"
  - "test/cli-projects.ts"
found_in:
  change: "01M6PK1RMJMKXPXG5DJE1J9EYT"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "4190822f-71a1-48f8-a070-73b2810f16b5"
created_at: "2026-11-05T22:26:48.641Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

CLI tests may leave `baori-*` temporary folders in `$TMPDIR`: `baori-guard-*`, `baori-outside-*`, `baori-project-*`, `baori-copy-*`, `baori-lonely-*`, `baori-r2`, `baori-r3`. On 5 November 2026 one machine held 144 `baori-guard` folders, 15 `baori-outside`, 10 `baori-project`, 2 `baori-copy`, 2 `baori-lonely` and one each of `baori-r2` and `baori-r3`. Which tests leave them is not yet checked.

## Follow-up

Find which tests leave them and remove them in those tests.
