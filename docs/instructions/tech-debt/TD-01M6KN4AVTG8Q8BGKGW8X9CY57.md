---
id: "TD-01M6KN4AVTG8Q8BGKGW8X9CY57"
title: "The demo's reconcile finds nothing when given a real operation id"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "examples/acme-shop/agents/app/fakes/payments.ts"
  - "examples/acme-shop/agents/app/support/tools/IssueRefund.ts"
  - "runtime/internal/engine/engine.go"
found_in:
  change: "01M6KHPKVJMJV8DGJH9626JXXV"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "0af1cc99-9f87-4604-860b-168919d34330"
created_at: "2026-11-04T16:09:02.570Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`IssueRefund.reconcile(op)` calls `payments.find(op.id)`, and the fake compares that to the refund reference (`R-<order>-<n>`). It only finds a refund when the caller passes the reference as the id, which is what AC-24's test does. The wire sends `operationId` (runtime/internal/worker/wire/wire.go:110), so a real operation id would find nothing, always. Today nothing reaches it: the engine declares `Reconcile` (runtime/internal/engine/engine.go:42) and has no call site, and no worker exists. agents/refund/agent.yaml still says `reconcile: true # the tool can ask the provider what happened`.

## Why it matters

Accepted for now by FR-15 and NFR-7, and the comment warns against copying it. Once a worker calls reconcile, the demo will answer "not found" for a refund that went out, which is the wrong answer to the one question reconcile exists for.

## Fix

When `run` receives an operation id (a non-goal), record it on the issued refund and look up by it. Then AC-24's test should pass the real id.
