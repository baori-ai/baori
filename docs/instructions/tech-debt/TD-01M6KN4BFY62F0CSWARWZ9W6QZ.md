---
id: "TD-01M6KN4BFY62F0CSWARWZ9W6QZ"
title: "Old AC-n test titles can match a new spec's criteria by substring"
kind: "debt"
severity: "low"
status: "open"
files:
  - "test/guard-acceptance.test.ts"
  - "test/guard-load-acceptance.test.ts"
  - "test/tooling.test.ts"
found_in:
  change: "01M6KHPKVJMJV8DGJH9626JXXV"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "0af1cc99-9f87-4604-860b-168919d34330"
created_at: "2026-11-04T16:09:03.211Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

NFR-12 of the refund agent change asks that old test titles carrying ids of earlier changes be resolved, so none counts as proof for that change. Development did this in the demo's tests only. test/tooling.test.ts, test/guard-acceptance.test.ts and test/guard-load-acceptance.test.ts still have 176 lines with `AC-n` ids from earlier changes, and paqad's mapping matches by substring.

## Why it matters

Any change whose spec reuses these numbers can look proved by a test about something else. Review of the refund agent change checked by hand that every automated criterion there has its own test, so no criterion rests on an old title today. The mapping itself cannot tell the difference.

## Fix

Drop the ids from those titles once earlier changes no longer need them, keeping `test/guard-load-acceptance-proofs.ts` in step, or scope paqad's mapping to the change.
