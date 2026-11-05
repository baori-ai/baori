---
id: "TD-01M6PF7TXA70K3MSDMH9YJNR6V"
title: "checkEvent lets root keys named after Object.prototype members through the closed events schema"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/contract/schema/events.json"
  - "test/event-check-agreement.test.ts"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T18:23:49.140Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

`checkEvent` in `packages/contract` accepts an event carrying a root key named after a member of `Object.prototype`, while the root of `packages/contract/schema/events.json` says `unevaluatedProperties: false`. Measured with the project's ajv on Node 25.8.1 by the third review pass: on a valid `RUN_ERROR`, each of `constructor`, `valueOf`, `isPrototypeOf`, `toString`, `__proto__` and `hasOwnProperty` gives `ok: true`, while a plain unknown key and a field of another event type are refused. The root keyword is new in this change (main has none), so this came with the closure.

The cause is inferred, not traced: ajv seems to look up evaluated keys on a plain object, where these names are found through the prototype.

The Go helper `schematest.Events` refuses these keys, so it is stricter than ajv here. On a probe of 66 event shapes with 4 of these names added at the root, all 264 disagreements ran in that direction. The committed corpus in `test/event-check-agreement.test.ts` adds none of these names, which is why it reports 0 disagreements.

## Why it is not fixed here

No event the guard writes carries these keys, and production validates no event stream. A fix sits in how the contract package reads the schema, or in a check beside ajv, which is outside the last fix round.

## Follow-up

Before anything takes an event stream from outside as checked by `checkEvent`, refuse these names at the root, and add them to the corpus so the two sides are held to the same answer.
