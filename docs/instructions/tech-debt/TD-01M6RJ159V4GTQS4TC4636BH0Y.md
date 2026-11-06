---
id: "TD-01M6RJ159V4GTQS4TC4636BH0Y"
title: "The component script skipped .jsx files, class components and anonymous default exports; other forms are in RL-7e6c"
kind: "gap"
severity: "low"
status: "closed"
files:
  - ".paqad/scripts/rules/react/components/001-one-component-per-file.mjs"
found_in:
  change: "01M6R9MD3DG50WHCHMWZNYTYBR"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "affce20a-e7a3-4812-9451-0ba671dd150a"
created_at: "2026-11-06T13:51:04.992Z"
reopened_at: null
issue: null
closed_reason: "Fixed: .jsx is in scope, class components (declaration or expression) count, an anonymous default export counts, and a function that returns createElement counts. Twelve fail fixtures that passed before and eight pass fixtures. A lone class named after its file passes RL-7e6c by design; RL-a9a0, which bans classes, stays a review rule."
---

## What

Two components in a .jsx file give 0 findings, while the style and network scripts read .jsx. Two class components and an anonymous default export in one .tsx also give 0 findings. The script header discloses the function-only reading, and RL-a9a0 bans classes only by review.

## Follow-up

Add .jsx to the scope and count class components, with fixtures.
