---
id: "TD-01M6RJ15YR3DRQB5H0SZ28S9TR"
title: "The style prop script missed a JSX spread and createElement; style set from code stays open"
kind: "gap"
severity: "low"
status: "closed"
files:
  - ".paqad/scripts/rules/react/styling/002-style-prop-allowlist.mjs"
found_in:
  change: "01M6R9MD3DG50WHCHMWZNYTYBR"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "affce20a-e7a3-4812-9451-0ba671dd150a"
created_at: "2026-11-06T13:51:05.662Z"
reopened_at: null
issue: null
closed_reason: "Fixed: the script judges a spread of a literal as if written out, refuses a spread it cannot read on any element, and reads createElement and cloneElement, imported under any name or on React, in .ts too. RL-dd44 says so. Ten fail fixtures passed before. element.style.x = y from code stays unseen, as the script header says."
---

## What

`<div {...{ style: { color: 'red' } }} {...p}>` and `createElement('i', { style: { color: 'red' } })` give 0 findings. The script header discloses this, RL-dd44 does not, and AC-8 names a spread that cannot be read statically.

## Follow-up

Flag a JSX spread, or say in RL-dd44 that a spread is review only.
