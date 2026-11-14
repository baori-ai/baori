---
id: "TD-01M6XEVV1GKR7JRBWZDPWQ1RBT"
title: "A hostile agent file can forge the compile child's one-line answer, plan or catalog-coded problem"
kind: "gap"
severity: "medium"
status: "closed"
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
closed_reason: "The parent re-derives what it trusts: it checks the answered plan against the manifests it holds, keeps a problem's code only when the child can honestly give it, and cleans and caps the message (hardening sweep 2, FR-13). Tests: AC-20, TD-01M6XEVV1G and FR-13 in packages/baori/test/compile-child-forgery.test.ts."
---

## What

## What

The compile child answers on stdout, and the agent file's top-level code runs in the same process before the answer is written. It can write its own line with `fs.writeSync(1, ...)` and call `process.exit(0)`, or replace `process.stdout.write` so the real answer never leaves, and the parent's `buildInChild` in `packages/baori/src/compile/evaluate/run-child.ts` accepts that single line. A forged `{ "plan": ... }` reaches `compileAgent` past `buildPlan`, the declaration checks and the slot evaluation, checked only by `checkConnections` and `checkPlan`. A forged `{ "problem": { "code": <any catalog code>, "message": ... } }` becomes a BuildError with that code and a message the parent does not clean. Before this change the same route forged only the slot outcomes; the parent built the plan from its own import.

## Why it is not fixed in this change

The agent file shares the realm that writes the answer, so no channel or nonce in the child is out of its reach. It is the same class as TD-01M6NW5GDS2G52W9ZHA0SA4KZM.

## Follow-up

`packages/baori/api.md` states this limit. Settle with the sandbox step: the answer must come from code the agent file cannot reach, or the parent must re-derive what it trusts.

## Closed by hardening sweep 2 (14 November 2026)

No channel out of the child can be trusted while the agent's code builds the plan, so the parent no longer trusts the answer as given. After `buildInChild`, `compileWithWarnings` checks the plan again against what this process holds itself (`packages/baori/src/compile/recheck/plan-declarations.ts`): it is for the agent asked, and every tool in it, a sub-agent's included, is declared in its agent's `agent.yaml` at that access and granted its connection. A problem keeps its catalog code only when it is one the compile child can honestly raise (`honest-codes.ts`); any other code becomes `evaluator-stopped`, and every message is stripped of control characters and capped at 2,000 characters (`answered-problem.ts`). A forged answer now gets no further than an honest hostile agent file would.
