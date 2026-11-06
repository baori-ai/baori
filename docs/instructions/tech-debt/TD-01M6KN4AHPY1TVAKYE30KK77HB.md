---
id: "TD-01M6KN4AHPY1TVAKYE30KK77HB"
title: "npm run knip fails on the root test:tap script and the paqad-ai binary"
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

`npm run knip` exits 1. It reports `tap` from the root `test:tap` script as an unresolved import, and the `paqad-ai` binary the tests call, which no manifest lists. The living view change ended the two findings in packages/view.

## Why it matters

AC-23 of the refund agent change says knip passes. It cannot while these stand, so nothing guards dead code until they are fixed.

## Fix

Fix or ignore the two items in knip.json, then add knip to the AC-23 command list in test/refund-acceptance.test.ts.
