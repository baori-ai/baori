---
id: "TD-01M6T8BCKNZ8T60C8SXVQCHAX8"
title: "npm run test:tap exits 1: the view's reporters clash with the NODE_OPTIONS tap reporter"
kind: "bug"
severity: "high"
status: "closed"
files:
  - "package.json"
  - "packages/view/package.json"
found_in:
  change: "01M6SA4J054A0YTSTVKN5Q7YD9"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "620df404-ef12-466d-a085-ae73f6a2d49a"
created_at: "2026-11-07T05:40:23.257Z"
reopened_at: null
issue: null
closed_reason: "Fixed: packages/view/scripts/run-tests.ts puts the reporter NODE_OPTIONS names in place of the screen reporter, so npm run test:tap passes end to end as TAP, with the lcov written and the per-file floor run; test-run.test.ts holds it."
---

## What

`npm run test:tap`, the test command in `.paqad/project-profile.yaml`, exits 1 on HEAD. `packages/view` sets `--test-reporter=spec` and `--test-reporter=lcov` with two destinations in its `test` script. `NODE_OPTIONS=--test-reporter=tap` makes that three reporters, and Node stops with ERR_INVALID_ARG_VALUE: "must match the number of specified --test-reporter-destination". No view test runs. npm then fails the workspace run, so `&&` skips the tooling and Go tests too. Plain `npm test --workspace packages/view` passes 265. Reproduce: `NODE_OPTIONS=--test-reporter=tap npm test --workspace packages/view`. Found in documentation sync, which may not touch source.
