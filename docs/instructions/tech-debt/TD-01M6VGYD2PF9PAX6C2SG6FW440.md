---
id: "TD-01M6VGYD2PF9PAX6C2SG6FW440"
title: "AC-54 page test races its approve click against waitForResponse"
kind: "bug"
severity: "low"
status: "closed"
files:
  - "packages/view/test/page-two-plays.test.ts"
found_in:
  change: "01M6VD4WXSBD8J5ED8NKF3ZKK4"
  issue: "14"
  stage: "review"
found_by: "paqad-review"
session: "e19d0f0b-fd33-423d-8500-563b2b7cf18a"
created_at: "2026-11-07T17:29:49.366Z"
reopened_at: null
issue: null
closed_reason: "Fixed on main before this sweep (commit 17a0ab4): both AC-54 clicks in packages/view/test/page-two-plays.test.ts run inside Promise.all with their waitForResponse, so the wait is listening before the click. The file's other bare clicks wait on page state, not on a response. No product code was involved."
---

## What

packages/view/test/page-two-plays.test.ts:153-155 (and :164-165) click `.approve` and only then call `page.waitForResponse(...)`. When the fake guard answers before the listener is attached, the wait times out at the 10 s default. Seen once in the review stage's full `npm test` of packages/view on branch feature/14-play-as-a-journey (344 of 345 passed; the checks stage run passed it). The file is not touched by change 01M6VD4WXSBD8J5ED8NKF3ZKK4.

Fix: start the wait before the click, e.g. `await Promise.all([page.waitForResponse(...), page.click('.approve')])`, as page-story.test.ts AC-24 already does.
