---
id: "TD-01M90MQ7Z3V9K2T5W8XYJAKRF0"
title: "The view ships Plus Jakarta Sans as TrueType, not woff2"
kind: "debt"
severity: "low"
status: "open"
files:
  - "packages/view/public/fonts/jakarta-body.ttf"
  - "packages/view/public/fonts/jakarta-semibold.ttf"
  - "packages/view/src/tokens.css"
found_in:
  change: "01M90J8AGKXXV9EBQD5NTMNVDH"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "86ff5a6e-7258-4192-b3fe-c5a0ed561fdc"
created_at: "2026-12-04T15:00:00.000Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What happens

Developer kit 1.0 gives Plus Jakarta Sans as two TrueType files of about 96 KB each, and phase 1 of the console redesign ships them as they are, because no woff2 converter was available. They sit outside the 300 KB JS and CSS budget, but a page loads about twice the bytes woff2 would need, and a saved story file carries both as base64, about 250 KB more than before.

## Fix to consider

Convert both files to woff2 (latin subset), keep the family name and the two weights, swap the `src` of the two `@font-face` rules in `packages/view/src/tokens.css` to `format('woff2')`, update `SOURCES.md` with the new digests, and let `test/brand-tokens.test.ts` and `packages/view/test/bundle-size.test.ts` name the new files.
