# The contract

**State:** built. **Package:** `@baori/contract` (`packages/contract`). **Proven by:** `packages/contract/test/examples.test.ts` (5 tests).

## What it is for

Every part of Baori agrees on three documents: the plan (what an agent will do), `agent.yaml` (what it is allowed to do) and the event stream (what a run did). The contract writes those three down as JSON Schemas and gives everyone the same way to check them. The compiler, the guard, the living view and any outside package all depend on this one package, so they can never disagree about what a plan or an event looks like.

It has no Baori dependencies on purpose. A package that wants to plug into Baori needs only this.

## Features

| Feature | What it gives you | Docs |
| --- | --- | --- |
| The compiled plan | The shape of a plan: steps in order, what each reads, its fallback, retries, budget | [business](../features/plan-schema/business.md), [technical](../features/plan-schema/technical.md) |
| The manifest (agent.yaml) | The shape of the permission slip next to each agent | [business](../features/manifest-schema/business.md), [technical](../features/manifest-schema/technical.md) |
| The event stream | One event per step, in the AG-UI format | [business](../features/event-stream/business.md), [technical](../features/event-stream/technical.md) |
| Checking plans, manifests and events | Validators that return readable problems | [business](../features/validation/business.md), [technical](../features/validation/technical.md) |
| Types generated from the schemas | TypeScript types that always match the schemas | [business](../features/generated-types/business.md), [technical](../features/generated-types/technical.md) |
| The hand-written refund example | The refund agent written out by hand in all three documents | [business](../features/refund-example/business.md), [technical](../features/refund-example/technical.md) |

## Rules that govern it

- A schema change ships with its example and its test in the same change; `src/types.ts` is generated, never edited (RL-097f).
- The hand-written refund plan is what the compiler must produce (RL-5511).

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
