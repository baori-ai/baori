---
id: "TD-01M6JTNX3K5VM48GBGM4V0CR1K"
title: "A malformed /map answer on a plain write reaches /execute"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/step.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T08:26:46.757Z"
reopened_at: null
issue: null
closed_reason: "Before the operation is recorded, a write's mapped input is checked against its tool step's input schema with checkAgainst; a malformed /map answer is refused and /execute is never called (hardening sweep 2, FR-6). Tests: TestAC10AMalformedMapAnswerOnAPlainWriteIsRefusedAndNeverExecuted, TestTD01M6JTNX3KAWellFormedMapAnswerStillSendsAndAToolWithNoSchemaTakesAnyObject."
---

## What
A /map answer of `{}`, `{"input":null}` or `{"input":"x"}` on a plain write sends the write with that input, because `mapInput` (runtime/internal/engine/step.go:133) takes any object: probed, step done, one send, run completed. A bound write is refused, since `bind.Check` needs an object. So a malformed mapping answer can reach /execute, and whether the tool body then runs depends on a worker that does not exist yet. /execute `{}` counting as done is the same family, TD-01M6JRYRFMDWE5VN697PN44EF3.

## Why it is not a fix for this change
It is a write with no approval, so no one's approval is bypassed, and the values sent are not invented ones: the input is empty or the worker's own. A tool may legally take no input, so a blanket refusal is wrong. The fix is to check the mapped input against the tool step's `input` schema in the plan, with the `checkAgainst` already in runtime/internal/engine/kinds.go:131, before the operation is recorded.

## Resolution

`authorise` (runtime/internal/engine/write.go) checks the mapped input against the tool step's `input` schema with `checkAgainst` before the digest and the operation record. An answer of `{}`, `{"input":null}`, `{"input":"x"}` or an object missing a required field on a write whose tool has a schema is refused with `guard.blocked`, the step ends `refused` and `/execute` is never called. A tool with no schema keeps taking any input. Named tests in runtime/internal/engine/mapped_input_test.go: `TestAC10AMalformedMapAnswerOnAPlainWriteIsRefusedAndNeverExecuted` and `TestTD01M6JTNX3KAWellFormedMapAnswerStillSendsAndAToolWithNoSchemaTakesAnyObject`.
