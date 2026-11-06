---
id: "TD-01M6RJ14MH8SPXJYRFJC1H4Q29"
title: "npm run rules leaves out every __fixtures__ folder, even under packages/view/src"
kind: "gap"
severity: "low"
status: "open"
files:
  - "scripts/rules.mjs"
found_in:
  change: "01M6R9MD3DG50WHCHMWZNYTYBR"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "affce20a-e7a3-4812-9451-0ba671dd150a"
created_at: "2026-11-06T13:51:04.307Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

scripts/rules.mjs line 14, LEFT_OUT, drops any __fixtures__ folder anywhere, so a bad file in packages/view/src/__fixtures__/ reads green, and 148 tracked fixture files sit outside .paqad. The AC-6 test pins this and FR-47 allows it.

## Follow-up

Consider narrowing the exclusion to .paqad/scripts/rules. The working-tree limit the review named beside it is now stated on the stack page.
