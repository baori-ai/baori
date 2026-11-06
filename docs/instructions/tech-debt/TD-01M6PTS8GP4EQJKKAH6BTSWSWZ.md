---
id: "TD-01M6PTS8GP4EQJKKAH6BTSWSWZ"
title: "AC-23 lint can fail on a temporary project a CLI test is removing"
kind: "bug"
severity: "low"
status: "closed"
files:
  - "test/cli-projects.ts"
  - "test/refund-acceptance.test.ts"
found_in:
  change: "01M6PK1RMJMKXPXG5DJE1J9EYT"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "4190822f-71a1-48f8-a070-73b2810f16b5"
created_at: "2026-11-05T21:45:34.463Z"
reopened_at: null
issue: null
closed_reason: "Change 01M6PK1RMJMKXPXG5DJE1J9EYT ignores test/__fixtures__/tmp-* in eslint.config.js, .prettierignore and tsconfig.eslint.json, so the lint, format and typed lint inside test/refund-acceptance.test.ts never read a temporary project a CLI test is removing. Proven by the config test in test/tooling.test.ts."
---

## What

## What

`repoProject` in `test/cli-projects.ts` makes a temporary project under `test/__fixtures__/tmp-*` while `npm run test:tooling` runs its files at once. The lint inside `test/refund-acceptance.test.ts` (AC-23) runs `eslint .`, can list that folder and then fail with ENOENT when the CLI test removes it. Seen once on 5 November 2026: `test/__fixtures__/tmp-19gYyf/app/agents/solo/Solo.ts`. The checks run of the same code passed, so this fails only sometimes.

## Follow-up

Ignore `test/__fixtures__/tmp-*` in `eslint.config.js`, or make the temporary project elsewhere.
