# The compiled plan: API

What `@baori/contract` exposes for the compiled plan. Every name here is exported from `src/index.ts`. The schema `schema/plan.json` is the source of truth; the fields of a plan are in [technical.md](technical.md).

## Exports

| Export                                                                       | Kind     | Shape                                                                                                   | Purpose                                               |
| ---------------------------------------------------------------------------- | -------- | ------------------------------------------------------------------------------------------------------- | ----------------------------------------------------- |
| `Plan`                                                                       | type     | Generated from `plan.json`                                                                              | A whole compiled plan                                 |
| `Step`                                                                       | type     | Generated from `plan.json`, a union of the twelve step kinds                                            | One step of a plan                                    |
| `Envelope`, `Budget`, `Money`, `FailureAction`, `Retry`, `DataClass`, `Risk` | types    | Generated from the schemas                                                                              | The shared definitions a plan uses                    |
| `checkPlan`                                                                  | function | `(value: unknown) => Checked<Plan>`                                                                     | Validates a compiled plan against `plan.json`         |
| `walkPlan`                                                                   | function | `(plan: Plan, visit: (step: Step, path: string, depth: number) => void, options?: WalkOptions) => void` | Visits every step top to bottom with its dotted path  |
| `schemas.plan`                                                               | value    | The parsed `plan.json`                                                                                  | The raw schema, for editors, docs and other languages |
| `schemaIds.plan`                                                             | value    | `'https://baori.ai/schema/plan.json'`                                                                   | The schema's id                                       |

The package also serves the files themselves: `@baori/contract/schema/plan.json`, and the refund agent's plan at `@baori/contract/examples/refund/plan.json`.

## Behaviour

- A plan may carry `connections`, the grants copied from `agent.yaml`, as `name:read` or `name:write`. An inlined sub-agent plan carries its own agent's grants. A tool step may name its `connection`; the step's access is the connection's access, and the guard refuses the step when the plan does not grant that connection at that access.

- `checkPlan` never throws on bad input; it returns every problem at once. [The validation API](../validation/api.md) describes `Checked`, `Problem`, `WalkOptions` and `explain`.
- Unknown fields are refused, so a typo such as `modle` fails validation. Only the `metadata` maps take free fields.
- An approval step may name a dotted path in `canChange`, such as `meeting.start`, and may carry `changeKinds`, an object from each such name to `text`, `start` or `end`. `text` admits any changed string; `start` and `end` admit only an ISO 8601 date-time in the same form as the proposed value: no offset when the proposal has none, an offset when it has one, and an end must be after the start. Overlapping `canChange` names, such as `message` and `message.subject`, are refused by the compiler. The schema describes the field; the runtime enforces it.
- The contract only describes and checks a plan. The compiler in `baori` produces it.

## Example

```ts
import { readFileSync } from 'node:fs'
import { checkPlan, explain } from '@baori/contract'

const result = checkPlan(JSON.parse(readFileSync('examples/refund/plan.json', 'utf8')))
if (!result.ok) throw new Error(explain(result.problems))
console.log(result.value.steps.length)
```
