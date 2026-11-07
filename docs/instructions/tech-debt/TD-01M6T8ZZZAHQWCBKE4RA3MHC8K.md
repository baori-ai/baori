---
id: "TD-01M6T8ZZZAHQWCBKE4RA3MHC8K"
title: "Two root AC-3 golden tests skip since a later commit changed the contract examples"
kind: "debt"
severity: "low"
status: "open"
files:
  - "test/restructure-acceptance.test.ts"
found_in:
  change: "01M6SA4J054A0YTSTVKN5Q7YD9"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "620df404-ef12-466d-a085-ae73f6a2d49a"
created_at: "2026-11-07T05:51:38.448Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

Two root tests skip on this branch and on main: `AC-3: the golden has one added line...` and `AC-3: the one added line is the module...` in test/restructure-acceptance.test.ts:26. They stand down through `baseWithheld()` because commits after 7debb66 changed the golden, packages/contract/examples/refund/plan.json. Those commits, 6195cfb and 1cc38f7, came in from origin/main before this branch left it, and the branch's diff of packages/contract/schema and examples is empty, so INV-11 holds. The check itself no longer runs, and the root run reports them as 2 skipped.

## Fix later

Move the base commit of the golden check to one after the last intended example change, or retire the check, so that nothing stands down quietly.
