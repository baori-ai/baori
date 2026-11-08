---
id: "TD-01M6P8HK8NS9AJ1KWYABX375E9"
title: "compileAgent loads the agent file in the calling process, unsealed, so its top-level code can write outside the project"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "packages/baori/src/compile/compile-agent.ts"
  - "packages/baori/src/compile/evaluate/run-child.ts"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "checks"
found_by: "paqad-development"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T16:26:48.960Z"
reopened_at: null
issue: null
closed_reason: "For the agent file only: the compile child now loads the agent file, evaluates its slots, builds and serializes the plan; compileAgent never imports it and accepts only one JSON line holding a plan or a problem. test/evaluator-process.test.ts AC-1 compiles an agent file whose top level tries writeFileSync and node:sqlite outside the project and finds neither file; AC-2 refuses an agent file that prints junk or a fake plan. baori.config.ts is still imported in the calling process: TD-01M6X6KSWN8EQBKC2SEVZ1ACME."
---

## What

## What

The compile child in `packages/baori/src/compile/evaluate/run-child.ts` now runs with `--no-experimental-sqlite` (D-01M6P9QGPFXB4J25YY5D9DZNNM). `require`, `import` and `process.getBuiltinModule` of `node:sqlite` give nothing there and make no file; without the flag the same fixture made the file (`packages/baori/test/evaluator-process.test.ts`).

That does not end the route. `compileAgent` in `packages/baori/src/compile/compile-agent.ts` calls `agentOf` before the child, which imports the agent file in the calling process, with no permission model and no flag. Measured on Node 25.8.1: a file doing `new DatabaseSync(outside path).exec(...)` at its top, in a `try`, made the file from the calling process and compiled. So did a plain `writeFileSync` outside the project. A static `import 'node:sqlite'` stops at compile with `evaluator-stopped`, but only after that top-level code has run in the calling process.

## Why it is not fixed here

The owner's decisions cover the flag on both children. Sealing the calling process is not a flag: it builds the plan from the loaded class, so that is a change of how the compiler works.

## Follow-up

The owner accepted this as a named limit with no more code in this change (D-01M6PDQ9MJR3JQ5K6532CZNGG3). This entry stays open: the compile route is to be settled before live mode. One way to settle it is to build the plan without loading the file in the calling process. Running the child before `agentOf` would stop a file with a static import before any of its code runs, but not one that reaches for `node:sqlite` in a `try`.
