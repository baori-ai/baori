---
id: "TD-01M6K2XMXWZJ2YPDH81QKDYEEE"
title: "The compiled plans in engine testdata have no source in the repo, so nothing regenerates or checks them"
kind: "debt"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/any_failure_compiled_test.go"
  - "runtime/internal/engine/testdata/compiled/Direct.json"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T10:50:49.131Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The seven plans under `runtime/internal/engine/testdata/compiled/` are committed compiler output, and the flows they came from sit only in a scratch directory outside the repo. The header of `runtime/internal/engine/any_failure_compiled_test.go` gives each flow as one line of summary, with no classes or agent.yaml. Nothing in the repo can regenerate them, and no test compares them with what `packages/baori` compiles today, unlike the refund plan, which has a byte-equal test in `examples/acme-shop/agents/tests/support/refund-plan.test.ts`.

Checked on 3d49719: the scratch source recompiled through `compileAgent` is byte-equal to all seven, so there is no drift yet.

## Why it matters

A compiler change can move these plans away from what authors get while AC-49 stays green, and the test's claim that they are "unedited" compiler output can no longer be checked. The risk is to the proof, not to the guard: since 0d8f2c2 the engine reads no build-time reads, so these plans are used only for their step shapes.

## Fix

Move the flows into a committed fixture project, and add a test that compiles them and compares the bytes.
