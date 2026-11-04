---
id: "TD-01M6KW9ZJ7KRAGY1AZ2Z82D54J"
title: "A bare truthy read says is set where a set value can still fail the condition"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/baori/src/compile/condition-label.ts"
found_in:
  change: "01M6KQASRX9VZEAGX8FPV87H6R"
  issue: "5"
  stage: "review"
found_by: "paqad-review"
session: "72f62ab0-e813-4109-af29-5acc25450b53"
created_at: "2026-11-04T18:14:27.637Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

FR-11 reads a bare truthy check on anything but a plain boolean as "<path> is set". `positiveWords` in `packages/baori/src/compile/condition-label.ts:72` does this. The condition is false at 0, at an empty string and at a nullable boolean holding false, although each of those values is set. So `(c) => c.order.total` says "order total is set" and does not pass at 0. The negated form has the same problem. The refund plan has no such condition.

## Follow-up

Refuse a bare read whose schema is not a plain boolean or an object, so the developer writes the comparison or the words.
