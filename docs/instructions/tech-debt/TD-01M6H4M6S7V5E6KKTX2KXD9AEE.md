---
id: "TD-01M6H4M6S7V5E6KKTX2KXD9AEE"
title: "Contract schema enum values with no example (RL-6288)"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "packages/contract/schema/agent.json"
  - "packages/contract/schema/events.json"
  - "packages/contract/schema/plan.json"
found_in:
  change: "01M6GZDJMFCR8N3AZCWZVSY2WP"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "e495da16-f37b-42b4-9444-c1174ed0dd02"
created_at: "2026-11-03T16:42:08.039Z"
reopened_at: null
issue: null
closed_reason: "packages/contract/examples/coverage holds every schema enum value and step kind, and a test proves it."
---

## What

Pre-existing, not touched by change 01M6GZDJMFCR8N3AZCWZVSY2WP. RL-6288 reports 48 enum values and step kinds in packages/contract/schema/{agent,events,plan}.json (e.g. agent.json:28 "draft", plan.json:712 "waitFor", plan.json:792 "sequence", plan.json:814 "each") that no example under packages/contract/examples/ uses. Fix: add contract examples and tests that exercise each value. INV-12 forbids changing packages/contract in the SDK change, so this belongs to a contract change.

The worker change adds five more with no example: the `op` values `>=`, `<`, `<=`, `===` and `!==` of a condition's check in plan.json. The refund example uses only `>`.
