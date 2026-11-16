---
id: "TD-01M7GNXW0G06QBAFF5J2BCVY8C"
title: "Gates ran on Node 26, not Node 25, and connector-zendesk coverage fails on Node 26 (also on main)"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "packages/connector-zendesk/package.json"
found_in:
  change: "01M7G7Y3234VWCWP1MWFRS4H7P"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "7e1c3dda-9c37-4eaa-b355-2c187a78ae4a"
created_at: "2026-11-15T22:40:57.844Z"
reopened_at: null
issue: null
closed_reason: "The coverage failure was not Node 26: the connector suite loaded each fake as fake.js?suite=<n>, and Node's coverage keys scripts by URL, so every suite copy counted as separate, partly covered code beside the fully covered fake. packages/baori/src/connector/fresh-fake.ts now loads each run's fresh fake under a baori-fake: URL that coverage does not count, with its imports resolved from its real file; connector-zendesk reaches 100% lines and functions and 97.62% branches, and every connector package holds its floor. Guarded by packages/baori/test/connector-fresh-fake.test.ts. CI pins Node 25 in go-race.yml and verified-packages.yml; local gates still run on Node 26.13."
---

## What

AC-58 asks for npm run build and npm test on Node 25 offline. Node 25 is not installed on the development machine; every gate of change 01M7G7Y3234VWCWP1MWFRS4H7P ran on Node 26.13.0. On Node 26, `npm test` in packages/connector-zendesk fails its coverage threshold, and it fails the same way on main, so this branch did not cause it. Either install Node 25 for the gate runs (or pin it in CI), or find out why V8 coverage on Node 26 reports less for packages/connector-zendesk and adjust the threshold or the tests.
