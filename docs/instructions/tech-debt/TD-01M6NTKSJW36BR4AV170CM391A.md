---
id: "TD-01M6NTKSJW36BR4AV170CM391A"
title: "A denied write answers a stated failure on fakes, and this must not carry into live mode"
kind: "follow-up"
severity: "medium"
status: "closed"
files:
  - "packages/baori/src/worker/sealed/answers/execute.ts"
  - "packages/baori/src/worker/sealed/failures.ts"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T12:23:20.904Z"
reopened_at: null
issue: null
closed_reason: "Fixed by the owner's ruling D-01M6ZG8MD50Q3PWAVC1TGY0092. In live mode the guard reads every stated failure the worker answers for a write as no usable answer (statedInLive in runtime/internal/engine/write.go): the operation is unknown, a same-id retry is tried where allowed, and otherwise the run parks with no fallback (TestAC1InLiveModeADeniedWriteParksWithNoFallback). Fakes keep the denial as a stated failure that opens the fallback (TestAC2OnFakesADeniedWriteOpensItsFallback). The worker and its wire are unchanged."
---

## What

## What

On fakes, a boundary denial answers a stated failure on every tool, a write included (FR-25), and any other throw or invalid output from a write parks the run (FR-24). This rests on fakes: a denial proves only that the denied call sent nothing. An earlier in-process fake effect in the same tool body can have happened, and with `orUse` the fallback then runs. Any code can throw `ERR_ACCESS_DENIED`, which is tolerable on fakes only.

## Why it matters

A stated failure on a write tells the guard nothing happened and opens the fallback. In live mode a denied write's other effects cannot be assumed absent, so this rule must not carry over (INV-6).

## Follow-up

Before live mode, read a denial on a write as no usable answer.
