---
id: "TD-01M6NW5GDS2G52W9ZHA0SA4KZM"
title: "A sealed tool can forge a reply to another pending call through the IPC file descriptor"
kind: "gap"
severity: "medium"
status: "closed"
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
closed_reason: "Each call runs in its own sealed child, used once and bound to its one call id, and fake state lives in one sealed fake host (hardening sweep 2, FR-9, FR-10). Tests: AC-14 in packages/baori/test/worker-sealed-attacks.test.ts, FR-10 table test there, AC-17 and FR-9 in packages/baori/test/worker-fake-host.test.ts."
---

## What

## What

A tool in the sealed child can reach the IPC channel through its file descriptor. `worker/sealed/channel.ts` takes `process.send`, `process.channel` and the listeners out of reach, which is what FR-13 and AC-11 name, but the descriptor stays open and Node's permission model does not gate an existing descriptor. A probe on the real worker ran `writeSync(3, JSON.stringify({ id: 1, answer: { output: { forged: true } } }) + '\n')` from one tool, and the caller of another call, still pending, got `{"output":{"forged":true}}`. The call table reads every child message as untrusted in shape and matches by id, so a well shaped forged reply settles any call open at that moment, a `/condition` or a write's `/execute` included.

## Why it is not a fix for this change

The child's own Node needs the descriptor, so it cannot be closed from inside. Replies cannot carry a secret, as a tool can read the same descriptor. FR-39 keeps the promise at a seat belt for trusted code, and project code is trusted on fakes.

## Follow-up

State the limit in `packages/baori/api.md` beside the symbolic link limit. The sandbox step, before live mode, must not treat a worker's answer as isolated from the tools that ran beside it.

## Why it stays open after the hardening sweep (8 November 2026)

The sweep before live money looked for a fix it could build now and found none that is not the sandbox step:

- The fix is that no other call shares the process a tool runs in: one sealed child per call, used once. Fake systems keep their state in the one long-lived sealed child (`applyFakes` in `packages/baori/src/worker/sealed/child-main.ts`), so a lookup and the write after it read and change the same fake. A child per call breaks every fake that remembers a call, which the fakes rule (RL-dd28) needs.
- A reply cannot carry a secret, since a tool reads the same descriptor, and serializing calls does not help, since a tool's timer outlives its call and can answer the next one.
- RL-a00e puts the sandbox after the milestone.

The limit stays stated in `packages/baori/api.md`. Nothing describes the worker as sealed against this route. The sandbox step must give each call its own process, or keep fake state outside the process that runs tools.

## Closed by hardening sweep 2 (14 November 2026)

The sandbox step's two conditions are met. No other call shares the process a tool runs in: the front keeps one warm spare child with the project and its agents loaded, hands it exactly one call and starts the next spare (`packages/baori/src/worker/pool/one-per-call.ts`). The call table of that child opens only its own call id, once (`packages/baori/src/worker/call-table.ts`), so a reply written to file descriptor 3 for any other id is ignored, and no other call is pending in that process to forge for. Fake state is kept outside the process that runs tools: one sealed fake host loads `app/fakes` and the applied snapshot and answers `{connection, member, args}` with JSON, so a lookup and the write after it still read and change the same fake (`packages/baori/src/worker/fakehost/`).

`AC-14: a forged reply written to file descriptor 3 for another pending call does not settle it` performs the probe of this entry against the real worker: a held call stays pending while another tool writes forged replies for ids 1 to 64, and the held call gets its own answer.
