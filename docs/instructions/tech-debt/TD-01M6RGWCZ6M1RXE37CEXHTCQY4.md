---
id: "TD-01M6RGWCZ6M1RXE37CEXHTCQY4"
title: "An unanchored ledger/ pattern in .paqad/.gitignore drops a rule fixture, so a fresh clone fails npm test"
kind: "bug"
severity: "medium"
status: "closed"
files:
  - ".paqad/.gitignore"
  - "test/rule-lists.test.ts"
found_in:
  change: "01M6R9MD3DG50WHCHMWZNYTYBR"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "affce20a-e7a3-4812-9451-0ba671dd150a"
created_at: "2026-11-06T13:31:00.426Z"
reopened_at: null
issue: null
closed_reason: "Fixed: Ledger.ts is tracked, and a rule outside paqad's managed block in .paqad/.gitignore re-includes every rule fixture, so no folder name can drop one. A test holds this. npm run build then full npm test pass in a fresh clone with no remote at 3d4444d."
---

## What

The managed block in `.paqad/.gitignore` holds unanchored patterns. Line 49, `ledger/`, also ignores `.paqad/scripts/rules/baori/code-shape/005-cross-module-import/__fixtures__/fail/app/finance/agents/ledger/Ledger.ts`, which was never tracked. A fresh clone has only one of the two fail cases, so test/rule-lists.test.ts "AC-18: rule 005 warns at low severity" fails with 1 finding against 2, on main and on this branch. `npm run rules` stays green, because a script with one fail fixture left still counts as having fixtures. Any rule fixture folder named ledger, checks, compliance or tmp hits the same trap.

## Why it is not fixed here

The block is managed by paqad between markers, and this review is read-only. The pattern belongs in paqad's template.

## Follow-up

Anchor the patterns in paqad's template, for example `/ledger/`. In this repository, `git add -f` the fixture so a fresh clone has it. Then rule fixtures can use any folder name.
