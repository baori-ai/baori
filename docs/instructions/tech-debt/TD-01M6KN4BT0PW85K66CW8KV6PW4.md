---
id: "TD-01M6KN4BT0PW85K66CW8KV6PW4"
title: "A condition with no words gives a title ending in 'when '"
kind: "bug"
severity: "low"
status: "closed"
files:
  - "packages/baori/src/compile/lines.ts"
  - "packages/baori/src/compile/resolve/approval.ts"
found_in:
  change: "01M6KHPKVJMJV8DGJH9626JXXV"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "0af1cc99-9f87-4604-860b-168919d34330"
created_at: "2026-11-04T16:09:03.535Z"
reopened_at: null
issue: null
closed_reason: "Fixed by 7d55e13 in change 01M6KHPKVJMJV8DGJH9626JXXV, a small fix of a review finding within the intent of FR-2 and FR-3: an approval whose condition has no words or an empty label keeps its class title. Left as they were, since they predate this change: the condition label 'when ' and a gate's 'Stop unless ' for a condition with no words."
---

## What

## What

An approval whose condition has no words compiles with a dangling title. `.when(() => true)` and `.when('', (c) => ...)` both give the title `Lead when ` with a trailing space (checked on a copy of the refund agent change). `.when(() => true)` also gives the condition label `when `, which predates the refund agent change, and a gate has the same gap in `gateNamed`, which gives `Stop unless `.

## Why it matters

The title is what a person reads under the box and in the approval request's preview. It is rare, since a condition that reads nothing is odd in itself.

## Fix

Refuse a condition with no reads or an empty label, or fall back to the class title. Decide once for approvals and gates. This belongs with the derived-title work in baori-ai/baori#5.
