---
id: "TD-01M6JZ2PSNKJ2MT53MSGG1F6GG"
title: "An optional step's failure can turn a conditional approval into a skip"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "packages/baori/src/flow/nodes.ts"
  - "runtime/internal/engine/approval.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T09:43:40.583Z"
reopened_at: null
issue: null
closed_reason: "Fixed by 79b717a under D-01M6JZDJH3DKC2PBZFGZ7QAD36 (FR-52, AC-49): a false from an approval condition reading a failed step now asks a person."
---

## What

## What

An optional step's failure can turn a conditional approval into a skip, so the bound write goes out with no person. Compiled from `packages/baori` and run over HTTP on a worker that follows design 3.5:

`this.step(Screen).with(scr).optional().approval(Large).when((c) => c.screen?.risky).step(Pay).with(payL)`

The `/map` of `screen` throws and comes back as a stated error, the run sets `screen` to null (`runtime/internal/engine/step.go:206`), the condition reads false, `approval.skipped` is emitted and `pay` sends 140 with status completed. With a healthy `screen` answering `risky: true` the same plan waits for a person. The form that would fail closed, `c.screen.risky`, gives 0 sends with the approval failed, but the SDK types an optional step as possibly undefined, so TypeScript pushes an author to the form that skips.

## Why it is not a fix for this change

FR-6 says an optional failure continues with null and FR-12 says a false condition skips. The plan's own condition says so, and the guard cannot tell a false from "false because the input failed" under INV-1. This is a sharper case of TD-01M6JRYS26JQ9SYFSEFX8DYHYK. It is for the owner.

## Follow-up

Options: the compiler refuses a conditional approval that reads an optional step, or it refuses a condition reading a possibly undefined key unless the author says what a missing value means; or the owner accepts it as what `optional` means. Note that a worker answering `{ result: undefined }` serializes to `{}`, which fails closed, so the real worker's coercion of a condition's value to a boolean decides this path too, and it is not built yet.
