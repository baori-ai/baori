---
id: "TD-01M6JRYQZ3F19Q1QCA90EDFAR0"
title: "The guard does not validate a plan's enums and required fields, so a mistyped access runs a write as a read"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/kinds.go"
  - "runtime/internal/plan/decode.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T07:56:39.256Z"
reopened_at: null
issue: null
closed_reason: "Fixed by d6f41e4 and f9e1366 in change 01M6K6D6H9B7D6HW3JH5ZRXY5A (FR-1 to FR-16): every plan is checked against the contract schema at load and on reload, so a mistyped access is refused and never runs. Proved by TestAMistypedAccessIsRefusedAtLoad, with parity with checkPlan proved by TestTheGoCheckAgreesWithCheckPlanOnEveryContractExample (test/plan-parity.test.ts)."
---

## What

The guard loads a plan without validating it against packages/contract/schema/plan.json. `plan.Decode` (runtime/internal/plan/decode.go:15) refuses unknown fields and versions and `Engine.Check` (runtime/internal/engine/engine.go:139) checks kinds and counts, but enum values and required fields are not checked. `runTool` treats anything but exactly `write` as a read (runtime/internal/engine/kinds.go:32). Probed on ad4e3e2: a tool step with `access` missing, `wirte` or `WRITE` passes `Check`, and sends 99999 through /execute with no operation record, no write.sent and no approval check. An approval binding it fails, since it is no write, but with no approval nothing stops it.

## Why it is not a fix for this change

The compiler always emits a valid `access`, and a person hand-writing a plan can equally mark the tool `read`. So it reaches no compiled plan.

## Follow-up

Validate at load with internal/schema against the contract schema, or at least refuse a tool step whose `access` is not `read` or `write`.
