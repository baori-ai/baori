# The compiled plan: technical

**Schema:** `packages/contract/schema/plan.json`, id `https://baori.ai/schema/plan.json`, JSON Schema 2020-12. **Validator:** `checkPlan`. **Type:** `Plan`, `Step`.

## Top level

Required: `plan`, `agent`, `version`, `steps`. Also: `namespace`, `module`, `title`, `input`, `output`, `outputReads`, `risk`, `budget`, `onFailed`, `metadata`.

## Steps

`steps` is an ordered array. Each step is exactly one of twelve kinds (`oneOf` over `$defs`):

| Kind | Required beyond `kind` | Notes |
| --- | --- | --- |
| `tool` | `tool`, `access` | A tool call; `access` is `read` or `write` |
| `ai` | `step`, `model`, `output` | An AI step; the guard makes the call |
| `code` | none | A plain-code step, costs 0.00 |
| `gate` | `condition`, `otherwise` | `stopUnless`, with what happens otherwise |
| `approval` | `approvers`, `via` | A person decides |
| `notify` | `via` | A message out to a channel |
| `wait` | none | A visible pause |
| `waitFor` | `event`, `within`, `otherwise` | Wait for an outside event |
| `agent` | `agent`, `plan` | A sub-agent, its plan inline |
| `parallel` | `steps` | Children run together |
| `sequence` | `steps` | Children run in order |
| `each` | `steps` | Over a list; after the first slice |

Every kind shares the `common` block: `id`, `title`, `reads`, `readsPartial`, `condition`, `optional`, `after`, `retry`, `timeout`, `risk`, `untrusted`, `budget`, `orUse`, `otherwise`, `tags`, `metadata`.

- `reads`: the context paths the step's mapping and condition read, recorded at build time by the recording proxy. `readsPartial` marks a step whose recorded reads may be incomplete; the view shows it.
- `orUse`: the fallback, itself a full step. Its output goes under the failed step's key.
- Shared definitions used across the contract: `dataClass`, `risk`, `duration`, `money`, `envelope`, `budget`, `retry`, `failureAction`, `semver`, `shortName`, `toolName`, `stepId`.

## Constraints

- Unknown fields are refused, so a typo such as `modle` fails validation (tested).
- The compiled plan of an agent must equal its hand-written plan (RL-5511). For the refund agent that target is `examples/refund/plan.json`.
