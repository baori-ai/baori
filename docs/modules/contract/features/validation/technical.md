# Checking plans, manifests and events: technical

**Source:** `packages/contract/src/index.ts`.

## API

| Export             | Signature                                                         | Does                                                                                         |
| ------------------ | ----------------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| `checkPlan`        | `(value: unknown) => Checked<Plan>`                               | Validates against `plan.json`                                                                |
| `checkManifest`    | `(value: unknown) => Checked<AgentManifest>`                      | Validates parsed YAML against `agent.json`                                                   |
| `checkEvent`       | `(value: unknown) => Checked<Event>`                              | Validates one event against `events.json`                                                    |
| `explain`          | `(problems: Problem[]) => string`                                 | One line per problem: `<path> <message>`                                                     |
| `walkPlan`         | `(plan, visit(step, path, depth), options?: WalkOptions) => void` | Visits every step top to bottom with its dotted path                                         |
| `schemas`          | `{ plan, agent, events }`                                         | The raw schemas, for editors, docs and other languages                                       |
| `schemaIds`        | `{ plan, agent, events }`                                         | The three `https://baori.ai/schema/*.json` ids                                               |
| `dataClasses`      | `['public', 'internal', 'personal', 'secret']`                    | In order of sensitivity                                                                      |
| `riskLevels`       | `['low', 'medium', 'high']`                                       | As in `agent.yaml`                                                                           |
| `eventTypes`       | the 14 AG-UI types                                                |                                                                                              |
| `customEventNames` | the 22 `CUSTOM` names                                             | Generated from `schema/events.json` into `src/types.ts`; `CustomEventName` is its union type |

```ts
type Problem = { path: string; message: string }
type Checked<T> = { ok: true; value: T } | { ok: false; problems: Problem[] }
```

`path` is the JSON pointer of the failing value, `/` for the root.

## How it works

- Two Ajv 2020-12 setups, both in strict mode, so an unknown keyword or format fails when the schema compiles:
  - The declaration Ajv (`newAjv` in `validate.ts`) behind the `check*` functions: `allErrors`, so every problem in a manifest, a plan or another contract document is reported at once, `allowUnionTypes`, and its own `date-time` format, `isDateTime` in `date-time.ts`, the only format the contract schemas use. It reads a date the way the guard's plan check in `runtime/internal/schema/format.go` does: a real calendar date, one separator that is a t in either case or white space, a time with a zone, and a leap second only at 23:59 in UTC, so month 13, hour 24 and 29 February 2026 are refused (D-01M78Y6K9CX2V4QVTT97GCCJ4S). RL-79c6 allows a project-defined format; the runtime-data Ajv below stays in fast mode.
  - The runtime-data Ajv (`runtimeAjv` in `runtime-ajv.ts`) behind `checkValue`, which checks connector answers and tool inputs and outputs: no `allErrors`, so it stops at the first problem, `allowUnionTypes`, `strictTypes` off, so a schema that leaves out a type is checked without a warning while the rest of strict mode stays on, and `ajv-formats` in fast mode with the formats a connector or OpenAPI spec may name: `int32`, `int64`, `float`, `double`, `byte`, `binary`, `password`, `date`, `time`, `date-time`, `duration`, `email`, `hostname`, `ipv4`, `ipv6`, `uri`, `uri-reference`, `uri-template`, `uuid`, `regex`, `json-pointer` and `relative-json-pointer`. Any other format is unknown and the schema does not compile. It also registers the OpenAPI `example` keyword and every `x-` vendor key the schema carries. A schema that does not compile is one problem, `the schema itself cannot be read: <why>`, naming the keyword or format.
- `dataClass` is registered as a keyword in both setups so it is allowed on schema properties without effect on validation; the guard and the view read it.
- All three schemas are added by id, so `agent.json` and `events.json` can reference `plan.json` definitions.
- Schemas load from `../schema/` relative to the compiled file, so they ship in the package's `files`.

## Closed schemas

An unknown field is refused. `events.json` closes its root with `unevaluatedProperties: false`, so each event accepts only the fields its `oneOf` branch and the root declare. The maps that hold free data say so with `additionalProperties: true`, and the check stops at them: `snapshot`, `value`, `shows`, `proposed` and `change` in `events.json`, and both `metadata` maps in `plan.json`.

`runtime/internal/plan/plan.schema.json` is a copy of `plan.json`, kept byte-equal.

The Go checker works out `unevaluatedProperties` at compile time and stays fail-closed: beside `oneOf`, `if` and the other value-dependent keywords it is a compile error, so `schema.Compile` refuses `events.json`. Production validates no event stream. The Go tests use `schematest.CompileEvents` in `runtime/internal/schema/schematest`: it strips that root keyword, uses `Compile`, and checks an event's keys against the root's properties and those of the def its type selects. `test/event-check-agreement.test.ts` holds it to ajv on a corpus of mutated events.

## Parity with the guard

`test/plan-parity.test.ts` (`TestTheGoCheckAgreesWithCheckPlanOnEveryContractExample`) gives `checkPlan` and the guard's `plan.Validate` the same files and asks for the same accept or refuse verdict. It walks `packages/contract/examples`, failing on an empty walk, and adds cases derived from the refund plan and the compiled plans. It covers plans only, not events or manifests.

## `walkPlan` paths

A top-level step's path is its `id` (`lookups`). Children get dotted paths (`lookups.order`). It descends into `steps` of `parallel`, `sequence` and `each`, into a sub-agent's `plan`, and into `orUse`.

`WalkOptions` is `{ prefix?: string; depth?: number }`: the dotted path above the plan and the depth of its top steps. Both default to the top level.

Breaking change (3 November 2026): `walkPlan` took `prefix` and `depth` as third and fourth positional parameters; they moved into the `options` object. Callers that passed them must now pass `{ prefix, depth }`.

The refund example's test skips steps under `fraud.` when it checks that each step's tools are in the agent manifest, because the `fraud` sub-agent has its own manifest.
