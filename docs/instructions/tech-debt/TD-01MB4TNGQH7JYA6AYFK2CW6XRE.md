---
id: "TD-01MB4TNGQH7JYA6AYFK2CW6XRE"
title: "A person can confirm a wider policy without opening the change"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "docs/requirements.md"
  - "runtime/internal/egret/widening/handler.go"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T01:15:41.105Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

The page a person uses to widen a trust policy shows "See the change" beside "Confirm the change". Nothing makes the person open the first before the second. The confirmation is bound to the digest of the change that waits, so what is confirmed is always what is shown there. The person may not have looked.

## Why after launch

The page already says in counts what the change opens, and the confirmation asks for a fresh passkey. A rule that the view was opened proves a click and not that somebody read it, so it needs a design and not only a check.

## What would close it

The whole change on the page that confirms it, or a confirmation the server accepts only after it served the view of the same digest to the same session, with a test for each road.
