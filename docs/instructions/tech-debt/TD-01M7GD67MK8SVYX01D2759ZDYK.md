---
id: "TD-01M7GD67MK8SVYX01D2759ZDYK"
title: "Run search has no browser walk proving two clicks"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "packages/view/src/components/rail/RunSearch.tsx"
found_in:
  change: "01M7G7Y3234VWCWP1MWFRS4H7P"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "7e1c3dda-9c37-4eaa-b355-2c187a78ae4a"
created_at: "2026-11-15T20:08:14.712Z"
reopened_at: null
issue: null
closed_reason: "packages/view/test/page-run-search.test.ts walks the real page on the fake guard: a failed run is found by its error code in two clicks (AC-28, AC-30), by keyboard in order (AC-31) and across pages (AC-32)."
---

## What

AC-28 to AC-32 ask for render tests and a browser walk: the filter bar, keyboard order, focus, scroll kept on the next page. The search state, API and guard routes are tested; the components have no render test and no e2e walk yet.
