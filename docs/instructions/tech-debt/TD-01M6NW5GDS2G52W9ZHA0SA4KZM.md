---
id: "TD-01M6NW5GDS2G52W9ZHA0SA4KZM"
title: "A sealed tool can forge a reply to another pending call through the IPC file descriptor"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "packages/baori/src/worker/call-table.ts"
  - "packages/baori/src/worker/sealed/channel.ts"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T12:50:29.924Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

A tool in the sealed child can reach the IPC channel through its file descriptor. `worker/sealed/channel.ts` takes `process.send`, `process.channel` and the listeners out of reach, which is what FR-13 and AC-11 name, but the descriptor stays open and Node's permission model does not gate an existing descriptor. A probe on the real worker ran `writeSync(3, JSON.stringify({ id: 1, answer: { output: { forged: true } } }) + '\n')` from one tool, and the caller of another call, still pending, got `{"output":{"forged":true}}`. The call table reads every child message as untrusted in shape and matches by id, so a well shaped forged reply settles any call open at that moment, a `/condition` or a write's `/execute` included.

## Why it is not a fix for this change

The child's own Node needs the descriptor, so it cannot be closed from inside. Replies cannot carry a secret, as a tool can read the same descriptor. FR-39 keeps the promise at a seat belt for trusted code, and project code is trusted on fakes.

## Follow-up

State the limit in `packages/baori/api.md` beside the symbolic link limit. The sandbox step, before live mode, must not treat a worker's answer as isolated from the tools that ran beside it.
