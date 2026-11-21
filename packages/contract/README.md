# @baori/contract

The Baori contract: JSON Schemas for the plan, `agent.yaml`, the event stream and the entries document, with generated types and validators. Everything in Baori meets here.

## Install

The package is private to this repository for now. Installing at the root links it into every workspace:

```sh
npm install
```

Outside this repository it ships as a versioned tarball on the git tag `contract-v<version>`, pinned by version and
sha256 in `pins.json` (`npm run contract:pack`), never on the public npm registry. The five schemas Egret reads carry
`x-baori-contract-version`, recorded in `schema-versions.json`; the connector-protocol schemas live in
`schema/protocol/` and the conformance kit in `conformance/`.

## Example

```ts
import { checkPlan, explain } from '@baori/contract'

const result = checkPlan(JSON.parse(text))
if (!result.ok) throw new Error(explain(result.problems))
```

## Docs

See [the contract module](../../docs/modules/contract/index/summary.md).
