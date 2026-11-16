---
id: "TD-01M7JG4NTAPSCCZ09QZ0DMSKH8"
title: "connector-zendesk coverage floor fails: the suite's cache-busting fake import is counted as extra uncovered copies"
kind: "bug"
severity: "medium"
status: "open"
files:
  - "packages/baori/src/connector/checks-fake.ts"
  - "packages/connector-zendesk/package.json"
found_in:
  change: "01M7JBAX5RWZFGGSB40TD4Q4SG"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-16T15:38:18.250Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`npm test` in `packages/connector-zendesk` fails its 95% branch and function coverage floor on main as well as on this branch (all files 88.39% branches, 83.33% functions), while every file it lists is at 100% functions. The lcov report shows `fake.js` three times: the conformance suite imports the fake as `fake.js?suite=<n>` for a fresh module per run, and Node counts each of those instances as the same file with its own uncovered functions. The suite's own calls never use every search filter of the Zendesk fake, so those instances stay under the floor.

## Fix

Have the suite load the fake once per process instead of with a cache-busting query, or have the package's coverage report merge instances by path; then add a guard test that the zendesk package's coverage summary matches its per-file rows.
