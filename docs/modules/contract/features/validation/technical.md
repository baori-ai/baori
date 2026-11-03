# Checking plans, manifests and events: technical

**Source:** `packages/contract/src/index.ts`.

## API

| Export | Signature | Does |
| --- | --- | --- |
| `checkPlan` | `(value: unknown) => Checked<Plan>` | Validates against `plan.json` |
| `checkManifest` | `(value: unknown) => Checked<AgentManifest>` | Validates parsed YAML against `agent.json` |
| `checkEvent` | `(value: unknown) => Checked<Event>` | Validates one event against `events.json` |
| `explain` | `(problems: Problem[]) => string` | One line per problem: `<path> <message>` |
| `walkPlan` | `(plan, visit(step, path, depth), prefix?, depth?) => void` | Visits every step top to bottom with its dotted path |
| `schemas` | `{ plan, agent, events }` | The raw schemas, for editors, docs and other languages |
| `schemaIds` | `{ plan, agent, events }` | The three `https://baori.ai/schema/*.json` ids |
| `dataClasses` | `['public', 'internal', 'personal', 'secret']` | In order of sensitivity |
| `riskLevels` | `['low', 'medium', 'high']` | As in `agent.yaml` |
| `eventTypes` | the 14 AG-UI types | |
| `customEventNames` | 12 names | Incomplete, see the event stream |

```ts
type Problem = { path: string; message: string }
type Checked<T> = { ok: true; value: T } | { ok: false; problems: Problem[] }
```

`path` is the JSON pointer of the failing value, `/` for the root.

## How it works

- One Ajv 2020-12 instance, created on first use, with `allErrors` (every problem, not just the first), `strict: false`, `allowUnionTypes`, and `ajv-formats`.
- `dataClass` is registered as a keyword so it is allowed on schema properties without effect on validation; the guard and the view read it.
- All three schemas are added by id, so `agent.json` and `events.json` can reference `plan.json` definitions.
- Schemas load from `../schema/` relative to the compiled file, so they ship in the package's `files`.

## `walkPlan` paths

A top-level step's path is its `id` (`lookups`). Children get dotted paths (`lookups.order`). It descends into `steps` of `parallel`, `sequence` and `each`, into a sub-agent's `plan`, and into `orUse`.
