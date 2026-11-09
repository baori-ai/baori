---
id: "TD-01M6P43JHH1YQ6VS0FQ2J3A7R3"
title: "A sealed tool can write outside scratch through node:sqlite, which the permission model does not gate"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "packages/baori/src/worker/sealed/refuse-copies.ts"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T15:09:15.146Z"
reopened_at: null
issue: null
closed_reason: "Already closed in code: the sealed worker child runs with --no-experimental-sqlite (packages/baori/src/worker/child-flags.ts), as the compile child does. test/worker-boundary-links.test.ts AC-10 runs DatabaseSync on a path outside scratch through import, require and process.getBuiltinModule, on a read and on a write: each is refused and no file exists afterwards. ATTACH and VACUUM INTO go through the same module and are gone with it."
---

## What

## What

A tool under the sealed child's flags can create a file anywhere its user may write, outside scratch, with `node:sqlite`. Measured on Node 25.8.1 on the real worker: `new DatabaseSync(path).exec('CREATE TABLE made (x)')` with a path outside scratch makes the file. `--permission` does not gate it. In a plain probe under the same kind of flags, `ATTACH` from an in-memory database and `VACUUM INTO` also wrote outside. `AC-10` and `INV-4` say no write outside scratch, and this is a route past them.

`test/worker-boundary-links.test.ts` in `packages/baori` pins it as open.

## Why it is not fixed here

The owner's decision D-01M6NWBRAZBP4P3K9YWPE49GNX closes `cp`, and it asks for other routes to be reported. Refusing `node:sqlite` would take a built-in away from every tool, including one using a database in scratch, so that choice is the owner's.

## Follow-up

Decide before live mode: refuse `node:sqlite` in the sealed child in the same place as `cp`, or state the limit in AC-10 and INV-4.
