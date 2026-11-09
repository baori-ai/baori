---
id: "TD-01M6XEVV1GKR7JRBWZDPWQ1RBT"
title: "A hostile agent file can forge the compile child's one-line answer, plan or catalog-coded problem"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "packages/baori/api.md"
  - "packages/baori/src/compile/evaluate/child-main.ts"
  - "packages/baori/src/compile/evaluate/run-child.ts"
found_in:
  change: "01M6X64KXAWNJTT4WS63GK4W0W"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "9d2620ea-43ca-487d-8a5a-304063cc52c8"
created_at: "2026-11-08T11:31:57.072Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The compile child answers on stdout, and the agent file's top-level code runs in the same process before the answer is written. It can write its own line with `fs.writeSync(1, ...)` and call `process.exit(0)`, or replace `process.stdout.write` so the real answer never leaves, and the parent's `buildInChild` in `packages/baori/src/compile/evaluate/run-child.ts` accepts that single line. A forged `{ "plan": ... }` reaches `compileAgent` past `buildPlan`, the declaration checks and the slot evaluation, checked only by `checkConnections` and `checkPlan`. A forged `{ "problem": { "code": <any catalog code>, "message": ... } }` becomes a BuildError with that code and a message the parent does not clean. Before this change the same route forged only the slot outcomes; the parent built the plan from its own import.

## Why it is not fixed in this change

The agent file shares the realm that writes the answer, so no channel or nonce in the child is out of its reach. It is the same class as TD-01M6NW5GDS2G52W9ZHA0SA4KZM.

## Follow-up

`packages/baori/api.md` states this limit. Settle with the sandbox step: the answer must come from code the agent file cannot reach, or the parent must re-derive what it trusts.
