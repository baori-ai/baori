---
id: "TD-01M6X6KSWN8EQBKC2SEVZ1ACME"
title: "baori.config.ts is imported in the calling process, unsealed"
kind: "gap"
severity: "medium"
status: "closed"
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
closed_reason: "baori.config.ts is read by the sealed config child with no environment and comes back as checked JSON; loadProject and the compile child take that data and never import the file (hardening sweep 2, FR-11, FR-12). Tests: AC-18, AC-19, FR-11 and FR-12 in packages/baori/test/config-sealed.test.ts."
---

## What

## What

`loadProject` in `packages/baori/src/project/load-project.ts` imports `baori.config.ts` in the calling process, with no permission model and no flag, for `baori build`, `baori dev`, `baori entries` and `compileAgent`. Top-level code in that file runs unsealed, so it can write outside the project, the same class of route as TD-01M6P8HK8NS9AJ1KWYABX375E9.

That TD is closed for the agent file only: the compile child alone imports it now. Nothing says all of a compile is sealed.

The compile child also imports the config, a second time, with an empty environment. A config that reads `process.env` can give the child another namespace or other connection hosts than the calling process, and nothing compares the two.

## Follow-up

Settle before live mode. One way: read the config in a sealed child, as the plan is now built, and hand its named export `config` back as JSON, since it is data.

## Closed by hardening sweep 2 (14 November 2026)

The config child in `packages/baori/src/compile/config/` reads `baori.config.ts` after config/, under the permission model with no write allowance and an environment that holds nothing (owner fork F5). Its `config` export comes back only as plain JSON (`config-not-data` otherwise), and a read of any environment variable from the file stops the build with `config-reads-env`, naming the variable, so the file cannot give one process another value than another. `loadProject` takes the config as data and never imports the file, and the compile child gets the same JSON from the parent, so the two can no longer differ.
