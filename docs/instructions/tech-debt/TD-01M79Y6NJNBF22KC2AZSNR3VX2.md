---
id: "TD-01M79Y6NJNBF22KC2AZSNR3VX2"
title: "Runs found running at start are shown interrupted and not resumed"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/cmd/guard/store.go"
found_in:
  change: "01M79SPBWF7HQBXNH7SZVRHYNT"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "d6affb52-d3fe-4a78-914a-8a4aa29a0690"
created_at: "2026-11-13T08:30:00.000Z"
reopened_at: null
issue: null
closed_reason: "Change 01M7Q85NN9S2J65NVHKXS7M45C: a run found running at start is resumed from its record, not shown interrupted; proven by TestAC119ARunFoundRunningAtStartIsResumedFromItsRecordNotInterrupted."
---

## What

By ruling, a run the guard finds in status running when it starts is marked stopped with reason interrupted and a RUN_ERROR event, and is not resumed.

## Why it matters

Work in flight at a crash or a stop has to be started again by a person.
