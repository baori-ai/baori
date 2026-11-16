# Types generated from the schemas: API

What `@baori/contract` exposes as TypeScript types. They are generated from the three schemas into `src/types.ts` and re-exported from `src/index.ts`; how they are made is in [technical.md](technical.md).

## Exports

| Export                                                                       | Kind  | Generated from                                | Purpose                                                                                                                |
| ---------------------------------------------------------------------------- | ----- | --------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| `Plan`                                                                       | type  | `plan.json`                                   | A whole compiled plan                                                                                                  |
| `PlanManifest`                                                               | type  | `plan.json` `$defs.manifest`                  | The agent's promise a compiled plan may carry: `job`, `owner` (`team`, `person`), `success`, `never` and `riskDrivers` |
| `Step`                                                                       | type  | `plan.json`, a union of the twelve step kinds | One step of a plan                                                                                                     |
| `DataClass`, `Risk`, `Envelope`, `Budget`, `Money`, `FailureAction`, `Retry` | types | `plan.json` definitions                       | The shared shapes a plan uses                                                                                          |
| `AgentManifest`                                                              | type  | `agent.json`                                  | An agent's `agent.yaml` as read                                                                                        |
| `Event`                                                                      | type  | `events.json`                                 | One event of a run's stream                                                                                            |

## Behaviour

- The types are only shapes; `checkPlan`, `checkManifest` and `checkEvent` do the validating, see [the validation API](../validation/api.md).
- `PlanManifest` is a separate type from `AgentManifest`: the plan carries only the promise, never `owner.alerts` or the rest of `agent.yaml`.
- `src/types.ts` is never edited by hand: a schema change is followed by `npm run generate --workspace packages/contract` in the same change.

## Example

```ts
import type { Plan, PlanManifest } from '@baori/contract'

const promiseOf = (plan: Plan): PlanManifest | undefined => plan.manifest
```
