---
id: "TD-01M6M61K525V0ZFA2GNAJBPASE"
title: "The plan schema's metadata objects are open, which RL-8b38 refuses"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "packages/contract/schema/plan.json"
  - "runtime/internal/plan/plan.schema.json"
found_in:
  change: "01M6M0S0BRKD7AAA05CCWMZWSH"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "39f44d62-e777-498b-813f-ecce708d20fd"
created_at: "2026-11-04T21:04:38.543Z"
reopened_at: null
issue: null
closed_reason: "plan.json metadata maps are marked additionalProperties true, and the runtime copy is refreshed; RL-8b38 reports 0 findings. D-01M6P5CTAJY25VT82VP141M9W7."
---

## What

## What

`packages/contract/schema/plan.json` has two open objects that RL-8b38 reports: `/properties/metadata` at line 65 and the `metadata` on a step at line 319, each `type: object` with no `additionalProperties`. The copy at `runtime/internal/plan/plan.schema.json` holds the same two. An unknown field inside `metadata` is accepted.

## Why it is not a fix for this change

Both date from the first contract commit (20bbb31). The repository restructure added only the `module` string, which moved these lines down by four. Closing them is a contract decision, since the description calls `metadata` an extension key for packages.

## What to do

Either give `metadata` a value schema with `additionalProperties`, as RL-8b38 allows for a map, or record why an extension key stays open and exempt it in the rule.
