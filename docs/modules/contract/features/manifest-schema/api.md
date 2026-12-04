# The manifest (agent.yaml): API

What `@baori/contract` exposes for the manifest. Every name here is exported from `src/index.ts`. The schema `schema/agent.json` is the source of truth; the fields of a manifest are in [technical.md](technical.md).

## Exports

| Export                                             | Kind     | Shape                                          | Purpose                                               |
| -------------------------------------------------- | -------- | ---------------------------------------------- | ----------------------------------------------------- |
| `AgentManifest`                                    | type     | Generated from `agent.json`                    | A whole manifest                                      |
| `DataClass`, `Risk`, `Envelope`, `Budget`, `Money` | types    | Generated from the schemas                     | The shared definitions a manifest uses                |
| `checkManifest`                                    | function | `(value: unknown) => Checked<AgentManifest>`   | Validates a parsed `agent.yaml` against `agent.json`  |
| `riskLevels`                                       | value    | `['low', 'medium', 'high']`                    | The values of `risk`                                  |
| `dataClasses`                                      | value    | `['public', 'internal', 'personal', 'secret']` | The classes `data.in` and `data.out` take             |
| `schemas.agent`                                    | value    | The parsed `agent.json`                        | The raw schema, for editors, docs and other languages |
| `schemaIds.agent`                                  | value    | `'https://baori.ai/schema/agent.json'`         | The schema's id                                       |

The package also serves the files themselves: `@baori/contract/schema/agent.json`, the refund agent's manifest at `@baori/contract/examples/refund/agent.yaml`, and manifests with the other `status` values at `@baori/contract/examples/coverage/`.

## Behaviour

- `checkManifest` takes the parsed value, not YAML text, so the caller parses the file first. It never throws on bad input; it returns every problem at once. [The validation API](../validation/api.md) describes `Checked`, `Problem` and `explain`.
- Unknown fields are refused, at the top level and in the nested objects.
- Each item of `knowledge` and the `memory` object refuse every field, because those fields are not designed yet. Only empty objects pass: `knowledge: [{}]` and `memory: {}`. Any other field gives a problem that names it, such as `/memory must NOT have additional property colour`.
- `metadata` stays open: a package can put any field there, at any depth, and validation accepts it.
- The generated type is looser than the validator for these parts: `knowledge` is `{}[]` and `memory` is `{}`, which TypeScript does not hold to empty. `checkManifest` is what refuses their fields.
- `connections` lists the grants from `config/connections.ts`, each as `name:read` or `name:write`, with no repeats. Read and write are separate grants: `payments:write` does not cover a read on `payments`. The schema checks the shape only; the build checks each grant against the tools and the connections. See [connections and config](../../../../instructions/connections/README.md).
- The contract only describes and checks a manifest. Checking the code against it is the build's work.

## Example

```ts
import { readFileSync } from 'node:fs'
import { parse } from 'yaml'
import { checkManifest, explain } from '@baori/contract'

const result = checkManifest(parse(readFileSync('examples/refund/agent.yaml', 'utf8')))
if (!result.ok) throw new Error(explain(result.problems))
console.log(result.value.name)
```
