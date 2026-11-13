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

The project's `tsconfig.json` extends `baori/tsconfig.starter.json`. The refund agent's flow is in `app/support/agents/refund/Refund.ts`; its permissions are in `app/support/agents/refund/agent.yaml` and the project's connections in `config/connections.ts`. `npx baori doctor` shows each connection green or grey. Compile it:

```ts
import { compileAgent } from 'baori'

const plan = await compileAgent({ root: process.cwd(), agent: 'refund' })
```

The result is byte for byte `packages/contract/examples/refund/plan.json`, proved by `tests/support/refund-plan.test.ts`. Run the tests with `npm test`.

## Run it

From this folder, `npm run dev` builds every agent into `.baori/plans/`, starts the guard and the worker on fakes, and prints a command that starts the refund on order `A-1001`. The run pauses at `largeRefund`; the block also prints how to answer it, and the run then finishes on zero tokens. Ctrl+C stops everything. Play on the view takes the next of the four samples, each a fresh order over 100 EUR (`A-1001`, `A-1003`, `A-1004`, `A-1005`; `A-1002` totals 40 and would not hold). A fifth Play, or the printed command run twice, asks for its approval and then fails at the refund, since the guard allows one refund per order. The failure line says so, and a new dev starts clean. `npm run build` only writes the plans. Go must be installed, since dev builds the guard. The sample is in `app/support/agents/refund/samples.json`.

A sample in `samples.json` that fails the input schema does not stop dev: the printed command gets a 400 naming the field. A SIGHUP sent to the `npm run dev` process alone stops nothing, and `kill -9` on dev leaves the guard running. See [the limits](../../docs/modules/framework/features/cli/business.md#limits).

## The shoe shop triage

The triage agent in `app/support/agents/triage/` is the shoe shop story of the memory and knowledge demos. It answers a customer mail from the five documents in `knowledge/policies`, searched by words on fakes with no key, and cites the passage it used. It remembers a returning customer in `CustomerNotes`: when Sara writes a second time about the same order, it apologises and `SecondContact` puts her at the top of the owner's list with "Second time about the same order". A question the documents do not answer, such as delivery to Belgium, goes to a person with no invented answer. Its samples are in `app/support/agents/triage/samples.json`; Play takes them in order. The living view shows the returning customer in the notebook and the cited passages on the bookshelf. `test/triage-acceptance.test.ts` at the root runs the whole story on a real guard on fakes.

## Docs

- [The framework API](../../packages/baori/api.md)
- [The module summary](../../docs/modules/acme-shop/index/summary.md)
- [Decisions made while building it](../../docs/decisions-during-build.md)
