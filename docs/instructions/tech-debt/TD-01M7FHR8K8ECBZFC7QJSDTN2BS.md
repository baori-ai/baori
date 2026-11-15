---
id: "TD-01M7FHR8K8ECBZFC7QJSDTN2BS"
title: "RL-fc32 lets a reasoned conditional skip through only when held in a named const"
kind: "debt"
severity: "low"
status: "open"
files:
  - ".paqad/scripts/rules/baori/testing/005-no-focus-or-skip.mjs"
  - "test/sign-in/proofs.ts"
found_in:
  change: "01M7FB69RZFS5C15TF5A2AVE03"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-15T12:08:45.377Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

RL-fc32 ("MUST NOT commit .only, .skip, todo or t.Skip") is enforced by .paqad/scripts/rules/baori/testing/005-no-focus-or-skip.mjs, whose third pattern catches an inline `test('name', { skip: ... }, fn)` but not the same option held in a named const. Four root suites now pass conditional, reasoned skips through a named const: test/restructure-acceptance.test.ts:26, test/worker-acceptance.test.ts:136, and on this branch test/lead-follow-up-acceptance.test.ts:19, test/lead-follow-up-docs.test.ts:13 and test/connector-zendesk-shop-acceptance.test.ts:19 (commit 14eeabb7 moved an inline option the rule flagged into a const). The skips are environment conditions with a stated reason (base commit absent, branch merged), not parked tests, so the rule's intent holds, but the rule text and the earlier ruling D-01M7BX37XJRDG7JXXZP7CNJDGG (hiding a call from the regex rejected as evasion) say otherwise. Needs an owner ruling through the rules workflow: either amend RL-fc32 to allow a conditional skip whose value is a reason string, and teach the script to accept it inline, or move these comparisons out of node:test skips.
