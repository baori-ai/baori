# The manifest (agent.yaml): technical

**Schema:** `packages/contract/schema/agent.json`, id `https://baori.ai/schema/agent.json`. **Validator:** `checkManifest` (takes the parsed YAML). **Type:** `AgentManifest`. **Exports:** [api.md](api.md).

Editors pick the schema up from the first line of the file:

```yaml
# yaml-language-server: $schema=https://baori.ai/schema/agent.json
```

## Fields

Required: `name`, `version`, `job`, `risk`.

| Group           | Fields                                                        |
| --------------- | ------------------------------------------------------------- |
| Identity        | `name`, `version`, `description`, `status`, `owner`           |
| Purpose         | `job`, `users`, `success`, `never`, `shape`                   |
| Risk            | `risk` (`low`, `medium`, `high`), `riskDrivers`               |
| Ways in and out | `entry`, `input`, `output`                                    |
| What it may use | `tools`, `steps`, `agents`, `models`                          |
| Data            | `data` (classes in and out, region, retention)                |
| Limits          | `budget` (`run` and `month` envelopes)                        |
| People          | `approvals`, `notifications`                                  |
| Secrets         | `secrets` (names only, each with the hosts it may be sent to) |
| Later           | `knowledge`, `memory`, `evals`                                |
| Telling people  | `compliance` (whether the agent says it is an AI)             |
| Extensions      | `metadata`                                                    |

## Conventions the schema encodes

- A tool is either a short form (`lookup-order: read`) or an object with `access`, `secrets`, `approval`, `unique`, `idempotency`, `reconcile`.
- Driver ids are keys, never `channel:target` strings: `owner.alerts: { slack: '#support-ai' }`, `notifications.refund-issued.slack`. The schema uses `patternProperties` for these.
- Names are the class name in kebab-case (`issue-refund`, `refund-issued`), per RL-0527.
- Duration strings (`2d`, `4h`) are allowed here and only here (RL-c6bf).

## The three parts with no fields yet

- `knowledge`: each item sets `additionalProperties: false` and defines no fields, so an item can only be an empty object until those fields are designed.
- `memory`: sets `additionalProperties: false` and defines no fields, so it can only be an empty object until those fields are designed.
- `metadata`: sets `additionalProperties: true`, so a package can put any field there. In the manifest it is the one written exception to RL-8b38; the free-form maps in `plan.json` and `events.json` are the other, kept by D-01M6P5CTAJY25VT82VP141M9W7.

## How the type is generated

`patternProperties` next to named properties produce a conflicting index signature, so `scripts/generate-types.ts` opens those objects instead (see [generated types](../generated-types/technical.md)). Validation still uses the real patterns.
