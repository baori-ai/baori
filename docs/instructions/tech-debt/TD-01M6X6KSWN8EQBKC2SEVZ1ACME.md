---
id: "TD-01M6X6KSWN8EQBKC2SEVZ1ACME"
title: "baori.config.ts is imported in the calling process, unsealed"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "packages/baori/src/project/load-project.ts"
found_in:
  change: "01M6X64KXAWNJTT4WS63GK4W0W"
  issue: null
  stage: "development"
found_by: "paqad-chief-architect"
session: "9d2620ea-43ca-487d-8a5a-304063cc52c8"
created_at: "2026-11-08T09:07:45.140Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`loadProject` in `packages/baori/src/project/load-project.ts` imports `baori.config.ts` in the calling process, with no permission model and no flag, for `baori build`, `baori dev`, `baori entries` and `compileAgent`. Top-level code in that file runs unsealed, so it can write outside the project, the same class of route as TD-01M6P8HK8NS9AJ1KWYABX375E9.

That TD is closed for the agent file only: the compile child alone imports it now. Nothing says all of a compile is sealed.

The compile child also imports the config, a second time, with an empty environment. A config that reads `process.env` can give the child another namespace or other connection hosts than the calling process, and nothing compares the two.

## Follow-up

Settle before live mode. One way: read the config in a sealed child, as the plan is now built, and hand its named export `config` back as JSON, since it is data.
