---
id: "TD-01M6NW71H7SGZ8BAT53YN9ERE8"
title: "The event schema's AG-UI objects are open, which RL-8b38 refuses"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "packages/contract/schema/events.json"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T12:51:20.209Z"
reopened_at: null
issue: null
closed_reason: "events.json root has unevaluatedProperties false and its free-form maps are marked additionalProperties true; RL-8b38 reports 0 findings. D-01M6P5CTAJY25VT82VP141M9W7."
---

## What

## What

`packages/contract/schema/events.json` has open objects that RL-8b38 reports: the root at line 1 and the `$defs` of the AG-UI events (`runStarted`, `runFinished`, `runError`, `stepStarted`, `stepFinished`, the tool call events, `textMessage`, `stateSnapshot`, `custom`), plus the free data at `stateSnapshot.snapshot`, `custom.value`, `shows`, `proposed` and `change`.

## Why it is not a fix for this change

All of them are on `main`. This change added only the closed `approvalExpired` definition, with `additionalProperties` false, and its reference. Closing the rest is a contract decision about the AG-UI format, and `shows`, `proposed` and `change` hold an author's own fields.

## What to do

Decide per object whether the event format is closed, and mark on purpose the ones that hold free data, so the rule stops reporting them.
