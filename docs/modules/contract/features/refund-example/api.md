# The hand-written refund example: API

This feature has no API of its own: no function, type or value in `src/index.ts` belongs to it. A reader uses its files, which `@baori/contract` serves under `@baori/contract/examples/refund/`, and checks them with [the validation API](../validation/api.md).

| File           | Load it as              | Check it with          |
| -------------- | ----------------------- | ---------------------- |
| `agent.yaml`   | YAML                    | `checkManifest`        |
| `plan.json`    | JSON                    | `checkPlan`            |
| `events.jsonl` | One JSON event per line | `checkEvent`, per line |

## Example

```ts
import { readFileSync } from 'node:fs'
import { checkPlan, explain } from '@baori/contract'

const url = new URL(import.meta.resolve('@baori/contract/examples/refund/plan.json'))
const result = checkPlan(JSON.parse(readFileSync(url, 'utf8')))
if (!result.ok) throw new Error(explain(result.problems))
```

See [technical.md](technical.md) for what each file holds.
