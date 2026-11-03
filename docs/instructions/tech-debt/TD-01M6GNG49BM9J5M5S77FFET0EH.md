---
id: "TD-01M6GNG49BM9J5M5S77FFET0EH"
title: "Unreachable fn.errors ?? [] branch in contract run()"
kind: "debt"
severity: "low"
status: "open"
files:
  - "packages/contract/src/index.ts"
found_in:
  change: "01M6GM6Z820ZPF0G62YTF4DRZW"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "5718149a-969a-49c6-8dcb-12388099a253"
created_at: "2026-11-03T12:17:45.766Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

`run` in packages/contract/src/index.ts maps `(fn.errors ?? []).map(toProblem)`. Ajv always sets `errors` to an array when a validator returns false, so the `?? []` side is a branch no test can reach. It is the one uncovered branch in the contract (branch coverage 95.45%, 21 of 22), which leaves one branch of headroom under the 95% gate and is a literal departure from FR-6 (no unreachable branches).

It stays because Ajv types `errors` as `null | ErrorObject[] | undefined`, and the rules forbid a non-null assertion. Options to clear it later: wrap Ajv behind a typed helper that returns `ErrorObject[]` (for example `fn.errors ?? []` moved into one tested seam with an injected validator), or test `run` directly through a hand-built ValidateFunction whose `errors` is null.
