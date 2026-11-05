# Acme Shop

The Baori demo: a support desk for a made-up webshop that runs on in-process fakes, with no key and no account. It holds a refund agent with parallel lookups, a fraud-check sub-agent, an approval over 100 EUR and four eyes over 1,000 EUR, a guarded write with a fallback, and a notification.

## Install

Node 25 or later.

```sh
npm install
npm run build
```

`npm run build` at the repository root builds `@baori/contract` and `baori`, which these tests import.

## Example

The project's `tsconfig.json` extends `baori/tsconfig.starter.json`. The refund agent's flow is in `app/support/agents/refund/Refund.ts`; its permissions are in `app/support/agents/refund/agent.yaml` and the project's connections in `baori.config.ts`. Compile it:

```ts
import { compileAgent } from 'baori'

const plan = await compileAgent({ root: process.cwd(), agent: 'refund' })
```

The result is byte for byte `packages/contract/examples/refund/plan.json`, proved by `tests/support/refund-plan.test.ts`. Run the tests with `npm test`.

## Docs

- [The framework API](../../packages/baori/api.md)
- [The module summary](../../docs/modules/acme-shop/index/summary.md)
- [Decisions made while building it](../../docs/decisions-during-build.md)
