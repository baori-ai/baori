---
id: "TD-01M79D14W1WHVX3YD0SREF972T"
title: "The shop refund fails every live run until run 2 brings the live memory and knowledge stores"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "examples/acme-shop/app/support/agents/refund/Refund.ts"
  - "runtime/cmd/guard/memory_store.go"
found_in:
  change: "01M782SV179QV8CM8S85ARHES9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "2dfde981-3b19-4b31-aa01-b9798ec96432"
created_at: "2026-11-13T02:50:47.017Z"
reopened_at: null
issue: null
closed_reason: "Run 2 keeps live memory and knowledge in the guard's durable store; TestAc58TheShopRefundInLiveModeRecallsSearchesAndFinishesOnTheDurableStore runs the refund live to the end."
---

## What

## What

The acme-shop refund agent opens with `recall(CustomerNotes)` and `search(Policies)`, with no `.orContinue()`. Run 1 of memory and knowledge builds the fake drivers only, so a guard in `--mode live` has no memory or knowledge store and every live refund run fails at its first step with the sentence "this guard has no memory store: customer-notes cannot recall; live mode has no memory store yet, the live store arrives in run 2 of memory and knowledge; run in fakes mode until then". Fakes and dev mode run the refund in full. The test "tech debt TD-01M79D14W1WHVX3YD0SREF972T" in test/memory-knowledge-guard-acceptance.test.ts, which runs TestTechDebtTD01M79D14W1WHVX3YD0SREF972TTheShopRefundInLiveModeFailsAtItsFirstRecall in runtime/internal/engine/refund_live_test.go, pins today's sentence.

## Why it matters

The shop example is the demo people run first. In live mode it now fails every run, where before this change it ran. The lines are kept as they are on purpose: adding `.orContinue()` only to hide the gap would teach the example a pattern the design does not want for a recall the reply depends on.

## Fix

Run 2 brings the Postgres memory and knowledge drivers. Configure them for live mode in the guard (runtime/cmd/guard/memory_store.go), then turn the pinning test into a live refund that recalls, searches and finishes.

The guard's memory expiry sweep scans the store on each tick of its one-second expiry clock, at most `memory.SweepEvery` (one second) apart and at most `memory.SweepLimit` (500) records per scan, both in runtime/internal/memory/retention.go. That is cheap on the in-process fake; when run 2 wires the Postgres memory store, raise `SweepEvery` (or the limit) to what a scan of that store costs.
