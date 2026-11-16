---
id: "TD-01M7GNXW0G06QBAFF5J2BCVY8C"
title: "Gates ran on Node 26, not Node 25, and connector-zendesk coverage fails on Node 26 (also on main)"
kind: "gap"
severity: "medium"
status: "open"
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
closed_reason: null
---

## What

AC-58 asks for npm run build and npm test on Node 25 offline. Node 25 is not installed on the development machine; every gate of change 01M7G7Y3234VWCWP1MWFRS4H7P ran on Node 26.13.0. On Node 26, `npm test` in packages/connector-zendesk fails its coverage threshold, and it fails the same way on main, so this branch did not cause it. Either install Node 25 for the gate runs (or pin it in CI), or find out why V8 coverage on Node 26 reports less for packages/connector-zendesk and adjust the threshold or the tests.
