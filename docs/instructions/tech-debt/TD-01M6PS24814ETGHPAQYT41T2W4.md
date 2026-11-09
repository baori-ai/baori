---
id: "TD-01M6PS24814ETGHPAQYT41T2W4"
title: "baori build has no driver discovery, readsPartial or output-growth note"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "packages/baori/src/cli/build/build-project.ts"
found_in:
  change: "01M6PK1RMJMKXPXG5DJE1J9EYT"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "4190822f-71a1-48f8-a070-73b2810f16b5"
created_at: "2026-11-05T21:15:27.849Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

Step 3 of the build order in `docs/design/application-structure.md` named three things `baori build` does not do yet.

- Driver discovery from installed `package.json` metadata (first-slice section 3.3).
- `readsPartial` written by the compiler.
- The note when an AI step's output grows past one field ("c.type is now an object; update its readers").

## Why it is not fixed here

By answer Q6 of change 01M6PK1RMJMKXPXG5DJE1J9EYT the CLI's warnings are the declared-but-unused ones only, and each of these has no consumer yet.

## Follow-up

Driver discovery belongs with the first driver package. The other two belong with step 4's living view, or the first change that needs them.

## Note, 9 November 2026

The driver registry is now built in: `packages/baori/src/connections/drivers.ts` names `http` and `fakes`, and an unknown driver stops the build naming `@baori/<driver>` without installing or importing anything. Discovery of driver packages from `package.json` is still open.
