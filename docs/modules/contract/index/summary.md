# The contract

**State:** built. **Package:** `@baori/contract` (`packages/contract`). **Proven by:** the tests in `packages/contract/test/`, `approvers.test.ts` among them.

## What it is for

Every part of Baori agrees on three documents: the plan (what an agent will do), `agent.yaml` (what it is allowed to do) and the event stream (what a run did). The contract writes those three down as JSON Schemas and gives everyone the same way to check them. The compiler, the guard, the living view and any outside package all depend on this one package, so they can never disagree about what a plan or an event looks like.

`@baori/contract/explain` gives `explainSteps(plan)`, the sentences of a plan in flow order, with no validator in its imports, for the view and `baori explain`. It has no Baori dependencies on purpose. A package that wants to plug into Baori needs only this.

## Features

| Feature                              | What it gives you                                                                                                                                                                                                                                                                                                                                                                                         | Docs                                                                                                                                                  |
| ------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| The compiled plan                    | The shape of a plan: steps in order, what each reads, its fallback, retries, budget, and the agent's optional promise                                                                                                                                                                                                                                                                                     | [business](../features/plan-schema/business.md), [technical](../features/plan-schema/technical.md), [api](../features/plan-schema/api.md)             |
| The manifest (agent.yaml)            | The shape of the permission slip next to each agent                                                                                                                                                                                                                                                                                                                                                       | [business](../features/manifest-schema/business.md), [technical](../features/manifest-schema/technical.md), [api](../features/manifest-schema/api.md) |
| The event stream                     | One event per step, in the AG-UI format                                                                                                                                                                                                                                                                                                                                                                   | [business](../features/event-stream/business.md), [technical](../features/event-stream/technical.md), [api](../features/event-stream/api.md)          |
| Checking plans, manifests and events | Validators that return readable problems                                                                                                                                                                                                                                                                                                                                                                  | [business](../features/validation/business.md), [technical](../features/validation/technical.md), [api](../features/validation/api.md)                |
| The ways in and the keys             | `entries.json`, what `entries/` compiles to, and `keys.json`, the hashed keys of `.baori/keys.json`, with their checks. The run-started event carries the actor                                                                                                                                                                                                                                           | [entries](../../../instructions/entries/README.md), [keys](../../../instructions/keys/README.md)                                                      |
| The connections                      | `connections.json`, what `config/connections.ts` compiles to: each connection's kind, exact hosts and env key names, never a value, with `checkConnections`. Plans and manifests carry `connections` grants, read and write apart                                                                                                                                                                         | [connections and config](../../../instructions/connections/README.md)                                                                                 |
| The models                           | `models.json`, what `config/models.ts` compiles to: each model name's pinned `driver:model-id` entries in fallback order with connection, price and most output tokens, never a key, with `checkModels`. Plans carry the agent's budget, its `park` setting included. Runs emit `model.attempt`, `budget.stopped`, `budget.raised`, `run.parked` with the reason `budget`, and the live-only `model.text` | [models](../../../instructions/models/README.md)                                                                                                      |
| The store                            | `store.json`, what `config/store.ts` compiles to: the Postgres connection the guard keeps its runs in, with `checkStore`. No `store.json` means the embedded store at `storage/baori.db`. The `postgres` connection driver is in `connections.json`                                                                                                                                                       | [store](../../../instructions/store/README.md)                                                                                                        |
| The connector tools                  | `tools.json`, every connector tool the build compiled, by grant name; `pinned.json`, the pinned tool list of an MCP connection with a hash per tool; `recorded.json`, its recorded answers; and `connector.json`, the `baori` block of a connector package. Each has a format version and a check: `checkTools`, `checkPinned`, `checkRecorded`, `checkConnector`. None holds a key                       | [connectors](../../../instructions/connectors/README.md)                                                                                              |
| The approvers                        | `approvers.json`, what `config/approvers.ts` compiles to: each person by identity with their roles and their user id per channel, never a token, with `checkApprovers`. A connector's `baori` block may carry `approvals`, the channel it serves and its scopes. Runs emit `approval.answer_refused` when a channel answer is refused                                                                     | [approval channels](../../../instructions/approval-channels/README.md)                                                                                |
| Memory and knowledge                 | Plans and manifests carry `memory` and `knowledge` grants, read and write apart, with the recall, remember, forget and search step kinds. The `memory:1` and `knowledge:1` driver wires, the passage format and untrusted marks on run input. Runs emit five memory and knowledge events. A connector may serve as a knowledge source                                                                     | [memory and knowledge](../../../design/memory-and-knowledge.md)                                                                                       |
| Types generated from the schemas     | TypeScript types that always match the schemas                                                                                                                                                                                                                                                                                                                                                            | [business](../features/generated-types/business.md), [technical](../features/generated-types/technical.md)                                            |
| The hand-written refund example      | The refund agent written out by hand in all three documents                                                                                                                                                                                                                                                                                                                                               | [business](../features/refund-example/business.md), [technical](../features/refund-example/technical.md), [api](../features/refund-example/api.md)    |

## Rules that govern it

- A schema change ships with its example and its test in the same change; `src/types.ts` is generated, never edited (RL-097f).
- The hand-written refund plan is what the compiler must produce (RL-5511).
- Every object in a schema is closed (RL-8b38). In the manifest, `metadata` stays open.

## Commands

```bash
npm test --workspace packages/contract
```

```bash
npm run generate --workspace packages/contract
```

## Coverage gate

`npm test --workspace packages/contract` fails below 95% lines, branches or functions in `src` (`src/types.ts` is generated and excluded). The flags need Node 22.8; the compiler's child evaluator needs Node 25, so `engines.node` is `>=25`.

## Known gap

- `examples/refund/APPENDIX.md` no longer matches the example files.

It is in [tech debt](../../../instructions/tech-debt/README.md).
