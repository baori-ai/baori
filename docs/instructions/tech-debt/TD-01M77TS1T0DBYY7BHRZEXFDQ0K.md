---
id: 'TD-01M77TS1T0DBYY7BHRZEXFDQ0K'
title: 'Three Playwright rule scripts held for their own change'
kind: 'follow-up'
severity: 'low'
status: 'open'
files:
  - '.paqad/scripts/rules-held/baori/testing/007-locator-actions.mjs'
found_in:
  change: '01M77P1C4PNSY5B1DHB9H1T52D'
  issue: null
  stage: 'documentation_sync'
found_by: 'paqad-documentation-sync'
session: 'c0aee51e-6903-4ec4-9444-a380e68c7661'
created_at: '2026-11-12T12:12:32.938Z'
reopened_at: null
issue: null
closed_reason: null
---

## What

Three Playwright rules (`baori/testing` 007 locator actions, 008 no waitForSelector, 009 locator evaluate) are held in `.paqad/scripts/rules-held/baori/testing/`. They wait for their own change that moves the tests onto them. Move each script back under `.paqad/scripts/` when the tests comply.
