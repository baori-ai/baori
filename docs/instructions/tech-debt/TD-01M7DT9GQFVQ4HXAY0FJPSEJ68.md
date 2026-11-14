---
id: "TD-01M7DT9GQFVQ4HXAY0FJPSEJ68"
title: "On fakes a per-person fake answers without the guard checking the sign-in"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/baori/src/connectors/fakes/package-fake.ts"
  - "runtime/internal/engine/kinds.go"
found_in:
  change: "01M7DFD65ZN3WQZERR15QBG80R"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-14T19:59:30.516Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

On fakes the guard completes a person's sign-in on its own page, and the worker gives a per-person fake the run's actor as the person, but the engine does not read the guard's sign-in rows before the worker answers: a run whose actor never signed in on fakes still gets that actor's fake answer, and only a run with no actor at all is refused (`connector-fake-sign-in`). In live mode the custody check refuses with the sign-in address as the spec says. The check on fakes needs a line in `runtime/internal/engine/kinds.go` (513 lines) or `engine.go` (381 lines), both over the 300-line limit and not allowed to grow, and the engine folder already holds 12 source files.

AC-8 itself is proven end to end on fakes by `test/connection-sign-in-demo.test.ts`: two people sign in on the guard's own page and each run, started through a real guard with that person's key, reads only that person's calendar. This debt is only the missing refusal of a person who never signed in.

Pinned by `TestAC57TheExecuteRequestCarriesTheRunPersonAndNoToken` in `runtime/internal/engine/actor_test.go` (the person is sent with no sign-in check) and by `AC-57: on fakes a per-person fake is given the run person and never a token, and no person is refused` in `packages/baori/test/fakes-signin.test.ts`.

Fix: split `kinds.go` below 300 lines, then send the person on fakes only after `signin.Service.StateOf` says the actor is signed in on that connection, and refuse otherwise with the custody sentence and its address.
