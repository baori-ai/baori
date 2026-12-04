---
id: "TD-01M902CN12DD2DYKHD0AYCEJY5"
title: "Firefox 159 will not start on the maintainer's Mac (macOS 27), so npm run test:firefox fails locally"
kind: "debt"
severity: "low"
status: "open"
files:
  - "Retry on a newer Playwright and Firefox, then run npm run test:firefox -w @baori/view locally."
found_in:
  change: "01M8ZXX2HN9Y017R16WYKCZJ11"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ede8ade4-7021-4742-bd80-d9ecf614f8fd"
created_at: "2026-12-04T08:23:03.344Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

packages/view/test/e4-stepup-firefox.test.ts

## Fix

Playwright's Firefox 159 fails with 'Could not find profile folder' on macOS 27, even when started by hand. The Firefox cases are in `packages/view/test/e4-stepup-firefox.test.ts` and run only by `npm run test:firefox -w @baori/view`, so that script fails on this Mac. CI runs it after installing chromium, webkit and firefox, and fails on a launch failure, so CI proves them.
