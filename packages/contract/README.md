# @baori/contract

The Baori contract: JSON Schemas for the plan, `agent.yaml` and the event stream, with generated types and validators. Everything in Baori meets here.

## Install

The package is private to this repository for now. Installing at the root links it into every workspace:

```sh
npm install
```

## Example

```ts
import { checkPlan, explain } from '@baori/contract'

const result = checkPlan(JSON.parse(text))
if (!result.ok) throw new Error(explain(result.problems))
```

## Docs

See [the contract module](../../docs/modules/contract/index/summary.md).
