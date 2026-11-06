---
id: "TD-01M6RJ16NK8XTB8WBWFY6TSPV3"
title: "The color script passed a to key and oklch, lab, lch and hwb; names outside color keys stay open"
kind: "gap"
severity: "low"
status: "closed"
files:
  - ".paqad/scripts/rules/react/styling/001-no-color-literals.mjs"
found_in:
  change: "01M6R9MD3DG50WHCHMWZNYTYBR"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "affce20a-e7a3-4812-9451-0ba671dd150a"
created_at: "2026-11-06T13:51:06.387Z"
reopened_at: null
issue: null
closed_reason: "Fixed: to is excused only as a JSX attribute, and oklch, oklab, lab, lch, hwb, color() with a color space, color-mix() and named CSS colors where a color goes are flagged; uppercase hex was already flagged. Fifteen fail fixtures passed before. RL-cc6b says so. A color name outside a color key (const c = 'red') stays a review matter, as the script header says."
---

## What

The `to` key in NOT_A_COLOR_BEFORE passes `{ from: x, to: '#ff0000' }`, a plain gradient shape, though `to` was meant for a router link. oklch(), hwb() and named colors also give 0 findings. RL-3610 leaves them to review, so the text agrees, but they are a way round it.

## Follow-up

Limit the `to` exclusion to JSX attributes and add oklch, lab, lch and hwb, with fixtures.
