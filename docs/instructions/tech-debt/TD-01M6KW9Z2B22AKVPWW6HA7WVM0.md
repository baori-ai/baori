---
id: "TD-01M6KW9Z2B22AKVPWW6HA7WVM0"
title: "A closing clause on one group entry reads as covering the whole group"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/baori/src/compile/resolve/parallel.ts"
found_in:
  change: "01M6KQASRX9VZEAGX8FPV87H6R"
  issue: "5"
  stage: "review"
found_by: "paqad-review"
session: "72f62ab0-e813-4109-af29-5acc25450b53"
created_at: "2026-11-04T18:14:27.129Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`titleOf` in `packages/baori/src/compile/resolve/parallel.ts:17` joins entry titles, so a closing clause on one entry reads as covering the group. The agreed refund title "Look up the order and customer, if you can" sits on a required order lookup beside an optional customer lookup, and the order lookup failing fails the run. FR-2 and FR-19 ask for this wording, and the owner reads it under AC-16.

With the optional entry first, the same code gives "Look up the customer, if you can and order" (from reading the code, not run).

## Follow-up

Have the compiler place an entry's clause so it covers only that entry, or refuse the composition and ask for a `.title`.
