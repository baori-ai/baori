# Validation: API

The public validation surface of `@baori/contract`. Every name here is exported from `src/index.ts`. The schemas in `schema/` (`plan.json`, `agent.json`, `events.json`) are the source of truth.

## Exports

| Export              | Kind     | Shape                                                                                                   | Purpose                                                                            |
| ------------------- | -------- | ------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------- |
| `checkPlan`         | function | `(value: unknown) => Checked<Plan>`                                                                     | Validates a compiled plan against `plan.json`                                      |
| `checkManifest`     | function | `(value: unknown) => Checked<AgentManifest>`                                                            | Validates a parsed `agent.yaml` against `agent.json`                               |
| `checkEvent`        | function | `(value: unknown) => Checked<Event>`                                                                    | Validates one event against `events.json`                                          |
| `checkConnections`  | function | `(value: unknown) => Checked<Connections>`                                                              | Validates `.baori/connections.json` against `connections.json`                     |
| `connectionsFormat` | value    | `1`                                                                                                     | The connections format version the build writes and the guard reads                |
| `explain`           | function | `(problems: Problem[]) => string`                                                                       | One line per problem: `<path> <message>`                                           |
| `walkPlan`          | function | `(plan: Plan, visit: (step: Step, path: string, depth: number) => void, options?: WalkOptions) => void` | Visits every step top to bottom with its dotted path                               |
| `WalkOptions`       | type     | `{ prefix?: string; depth?: number }`                                                                   | Where a walk starts: the dotted path above the plan and the depth of its top steps |
| `Problem`           | type     | `{ path: string; message: string }`                                                                     | One failure; `path` is the JSON pointer of the failing value, `/` for the root     |
| `Checked<T>`        | type     | `{ ok: true; value: T } \| { ok: false; problems: Problem[] }`                                          | The result of every `check*` function                                              |
| `schemas`           | value    | `{ plan, agent, events, entries, keys, connections }`                                                   | The raw schemas, for editors, docs and other languages                             |
| `schemaIds`         | value    | `{ plan, agent, events, entries, keys, connections }`                                                   | The `https://baori.ai/schema/*.json` ids                                           |

The types `Plan`, `Step`, `AgentManifest` and `Event` are generated from the schemas and exported with them, along with `DataClass`, `Risk`, `Envelope`, `Budget`, `Money`, `FailureAction` and `Retry`.

## Behaviour

- The `check*` functions never throw on bad input; they return every problem at once (Ajv `allErrors`). `checkValue`, which checks runtime data, stops at the first problem and returns one. `everyProblem(schema)` compiles a JSON Schema once and gives a function that returns every problem of a value, for a person who corrects them all at once; a schema that does not compile throws.
- `walkPlan` descends into the `steps` of `parallel`, `sequence` and `each`, into a sub-agent's `plan`, and into `orUse`. A child's path is its parent's path, a dot, and its `id`.
- Breaking change (3 November 2026): `walkPlan` took `prefix` and `depth` as positional parameters; they are now fields of `options`.

## Example

The refund example's compiled plan passes `checkPlan`.

```ts
import { readFileSync } from 'node:fs'
import { checkPlan, explain, walkPlan } from '@baori/contract'

const result = checkPlan(JSON.parse(readFileSync('examples/refund/plan.json', 'utf8')))
if (!result.ok) throw new Error(explain(result.problems))
walkPlan(result.value, (step, path, depth) => {
  console.log(`${'  '.repeat(depth)}${path} ${step.kind}`)
})
```

See [technical.md](technical.md) for how the validators are built.
