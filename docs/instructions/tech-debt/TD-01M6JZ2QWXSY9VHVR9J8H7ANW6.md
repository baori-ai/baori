---
id: "TD-01M6JZ2QWXSY9VHVR9J8H7ANW6"
title: "The evaluator cannot read a linked framework's own dependencies"
kind: "bug"
severity: "low"
status: "open"
files:
  - "packages/baori/src/project/allowance.ts"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T09:43:41.710Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`compileAgent` cannot compile a project outside the framework's own tree when the framework is linked in. `packages/baori/src/project/allowance.ts` allows the project, the framework folder and the `node_modules` above the project, and not the `node_modules` the framework resolves its own imports from. Running the evaluator directly from a scratch project gives `ERR_ACCESS_DENIED` on `node_modules/@baori/contract/package.json`, and the compile reports only "the evaluator stopped before it finished. Check that agents/shop/agent.ts and its classes load", which also names `agents/shop/agent.ts` when the module given was another file.

## Why it is not a fix for this change

It is SDK code this change does not touch, and it reaches only a linked framework, not an install where the dependencies sit in the project. It did stop compile probes in an earlier review, which reasoned about those shapes from reading.

## Follow-up

Add the `node_modules` above the framework to the allowance, and name the file that was evaluated and the denied path in the sentence.
