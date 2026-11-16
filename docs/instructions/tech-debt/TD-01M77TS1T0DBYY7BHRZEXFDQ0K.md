---
id: "TD-01M77TS1T0DBYY7BHRZEXFDQ0K"
title: "Three Playwright rule scripts held for their own change"
kind: "follow-up"
severity: "low"
status: "closed"
files:
  - ".paqad/scripts/rules-held/baori/testing/007-locator-actions.mjs"
found_in:
  change: "01M77P1C4PNSY5B1DHB9H1T52D"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "c0aee51e-6903-4ec4-9444-a380e68c7661"
created_at: "2026-11-12T12:12:32.938Z"
reopened_at: null
issue: null
closed_reason: "Closed by change 01M7H5NJDFVGMHQFPPWV7AS9N9: the view tests and the recording script now act, wait and read through locators (commit 0edd3d23), so the three Playwright scripts baori/testing 007, 008 and 009 run under .paqad/scripts/rules again, registered through paqad's register script, and npm run rules is green. Test: packages/view/test/playwright-calls.test.ts."
---

## What

Three Playwright rules (`baori/testing` 007 locator actions, 008 no waitForSelector, 009 locator evaluate) are held in `.paqad/scripts/rules-held/baori/testing/`. They wait for their own change that moves the tests onto them. Move each script back under `.paqad/scripts/` when the tests comply.
