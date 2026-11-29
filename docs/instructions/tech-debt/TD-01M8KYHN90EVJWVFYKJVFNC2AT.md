---
id: "TD-01M8KYHN90EVJWVFYKJVFNC2AT"
title: "A sign-in refused at a write step still records write.sent"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/kinds.go"
  - "runtime/internal/engine/write.go"
found_in:
  change: "01M8KW7PDSJQEJRMSQZ3QBXH77"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "cacb5d7a-1b9b-4f61-86f9-7b858464ed61"
created_at: "2026-11-29T15:25:00.023Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

On fakes, `heldOnFakes` (runtime/internal/engine/kinds.go:125) runs inside `sendOut`, which the write path calls after `write.sent` is emitted (runtime/internal/engine/write.go:258). A person whose sign-in is withdrawn while a run waits on an approval card reaches the write step, records `write.sent`, and then the step is refused, so the operation is marked failed although the worker was never called. Live has the same order (the token refusal happens inside `call(a).Send`). F9 only plays a withdrawal before the run starts, so nothing in this change hits it.

Fix: ask `Held` before the write emits `write.sent`, or emit a refused write outcome without `write.sent`, for both fakes and live. Add an engine test where the withdrawal happens while the run waits on an approval.
