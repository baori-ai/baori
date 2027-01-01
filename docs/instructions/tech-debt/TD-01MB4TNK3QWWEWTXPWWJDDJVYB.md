---
id: "TD-01MB4TNK3QWWEWTXPWWJDDJVYB"
title: "The console pane never drew the offer to open the full page"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "packages/view/src/state/pane/bridge.ts"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T01:15:43.541Z"
reopened_at: null
issue: null
closed_reason: "The pane needs no such offer. It loads in Chrome, Firefox and WebKit and offers no action that asks for a sign-in or a fresh confirmation. Tests: AC-1401 in packages/view/test/console-pane.test.ts, AC-24 in packages/view/test/page-pane.test.ts and AC-6 in packages/view/test/pane-bridge.test.ts."
---

## What

## What was found

The shipped console pane never drew the offer to open the full page. `paneNeedsFullPage`, `FULL_PAGE_WORDS` and `fullPageAddress` in `packages/view/src/state/pane/bridge.ts` are used by the proofs' own page alone.

## Evidence

The pane loads in Chrome, Firefox and WebKit, and it offers no action that needs a sign-in or a fresh confirmation, so there is nothing in it that a full page would have to finish. The shell around it opens the full page when the pane does not answer.
