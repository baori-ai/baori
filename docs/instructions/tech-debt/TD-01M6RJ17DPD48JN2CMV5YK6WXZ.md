---
id: "TD-01M6RJ17DPD48JN2CMV5YK6WXZ"
title: "The view coverage floor holds over no tests until the view has some"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/view/package.json"
found_in:
  change: "01M6R9MD3DG50WHCHMWZNYTYBR"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "affce20a-e7a3-4812-9451-0ba671dd150a"
created_at: "2026-11-06T13:51:07.162Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

packages/view has no test folder, so `npm test -w packages/view` runs nothing, exits 0 and prints 100%. The flags match contract and baori, but today no test exists to hold the floor.

## Follow-up

Say so on the stack page, and have the view change add real tests.
