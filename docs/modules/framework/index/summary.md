# The framework (SDK and CLI)

**State:** built (step classes, flow builder, compiler, the worker in `baori/worker` and the fakes in `baori/testing`). The [CLI](../features/cli/business.md) is built; driver discovery is still planned. **Package:** `baori`. API: [api.md](../../../../packages/baori/api.md); errors: [error catalog](../error-catalog.md).

## What it will be for

What developers write agents with. A developer learns three things: a step, an agent and `agent.yaml`. Steps are short classes (`Tool`, `AiStep`, `CodeStep`, `Approval`, `Notification`, `Event`); an agent is a class whose `flow()` reads like a paragraph. The framework guesses the obvious (keys, wiring, labels), checks the guess at build time, and asks with a sentence only when the guess is not safe.

The `baori` command builds agents into plans, runs the dev loop and explains a flow in plain words.

## What the manifest already fixes

| Item | Value |
| --- | --- |
| Entry points | `baori` (main), `baori/testing` (fakes) and `baori/worker` (`startWorker`) |
| CLI | `bin/baori.js` |
| Depends on | `@baori/contract`, `@standard-schema/spec`, `yaml` |
| Schema library | `zod` 4.2 or later as an optional peer; any Standard Schema library works |
| Tests | `tsx --test test/*.test.ts` |

## Planned scope in the first slice

From `docs/requirements.md` section 14, step 2 and step 3:

- Base classes and the flow builder with every first-slice modifier.
- The conventions (keys from class names, wiring by name, derived gate labels).
- The recording proxy that records each step's `reads` at build time.
- Driver discovery from installed `package.json` metadata, never by importing a driver.
- The compiler. Done when the refund classes compile to `packages/contract/examples/refund/plan.json`.
- The worker (mappings, conditions, tool bodies) and the fakes registry.
- `baori dev`, `baori build`, `baori explain`.

## Rules that will govern it

- Every build error is a `BuildError` with a sentence that says the fix (RL-6d9c).
- The naming grammar: no suffixes on step classes, verb plus object, time verbs in flows (`docs/instructions/rules/baori/naming-grammar.md`).
- The framework never calls a model (RL-8808).

## Typecheck

Has a `tsconfig.json` in the root project references, so `npm run typecheck` covers it.

Features are added to the module map as the code arrives.
