---
id: "TD-01M6KN4AHPY1TVAKYE30KK77HB"
title: "npm run knip fails on packages/view and the root test:tap script"
kind: "debt"
severity: "medium"
status: "open"
files:
  - "knip.json"
  - "package.json"
  - "packages/view/package.json"
found_in:
  change: "01M6KHPKVJMJV8DGJH9626JXXV"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "0af1cc99-9f87-4604-860b-168919d34330"
created_at: "2026-11-04T16:09:02.245Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`npm run knip` exits 1. It reports `@baori/contract` as an unused dependency of packages/view, and two unresolved imports: `tap` from the root `test:tap` script and `src/app.ts` from packages/view/package.json. Review of baori-ai/baorithe refund agent change ran knip on an export of origin/main and on HEAD: both exit 1 with the same items, so that change did not cause it.

## Why it matters

AC-23 of the refund agent change says knip passes. It cannot while these stand, and the view is a non-goal of the refund agent change (NFR-13), so nothing guards dead code until they are fixed.

## Fix

Fix or ignore the three items in knip.json or in packages/view, then add knip to the AC-23 command list in test/refund-acceptance.test.ts.
