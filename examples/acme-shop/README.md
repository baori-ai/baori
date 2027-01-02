# Acme Shop

The Baori demo: a support desk for a made-up webshop that runs on in-process fakes, with no key and no account. It holds a refund agent with parallel lookups, a fraud-check sub-agent, an approval over 100 EUR and four eyes over 1,000 EUR, a guarded write with a fallback, and a notification.

The app lives in `agents/` (AF-D165). Paths in this file are relative to it, and `npm run` and `npm test` run from `agents/`.

## Install

Node 26 or later. The guard comes ready with `npm install`; in a clone of the Baori repository dev builds it, which needs Go.

```sh
npm install
npm run build
```

`npm run build` builds every agent into `.baori/plans/`.

## Example

The project's `tsconfig.json` extends `baori/tsconfig.starter.json`. The refund agent's flow is in `app/support/agents/refund/Refund.ts`; its permissions are in `app/support/agents/refund/agent.yaml` and the project's connections in `config/connections.ts`. `npx baori doctor` shows each connection green or grey. Compile it:

```ts
import { compileAgent } from 'baori'

const plan = await compileAgent({ root: process.cwd(), agent: 'refund' })
```

The result is byte for byte `packages/contract/examples/refund/plan.json`, proved by `tests/support/refund-plan.test.ts`. Run the tests with `npm test`.

## Run it

From `agents/`, `npm run dev` builds every agent into `.baori/plans/`, starts the guard and the worker on fakes, and prints a command that starts the refund on order `A-1001`. The run pauses at `largeRefund`; the block also prints how to answer it, and the run then finishes on zero tokens. Ctrl+C stops everything. Play on the view takes the next of the four samples, each a fresh order over 100 EUR (`A-1001`, `A-1003`, `A-1004`, `A-1005`; `A-1002` totals 40 and would not hold). A fifth Play, or the printed command run twice, asks for its approval and then fails at the refund, since the guard allows one refund per order. The failure line says so. Runs live in `storage/baori.db`, so a paused approval and a finished run are still there after a restart of dev. Delete that file to start clean. The approver to type in the answer is named in `config/approvers.ts`: `sara` can answer `largeRefund`. Over 1,000 EUR two people answer: `sara` can answer `fourEyes`, and `maya` can answer `fourEyes`. `npm run build` only writes the plans. The sample is in `app/support/agents/refund/samples.json`.

A sample in `samples.json` that fails the input schema does not stop dev: the printed command gets a 400 naming the field. A SIGHUP sent to the `npm run dev` process alone stops nothing, and `kill -9` on dev leaves the guard running. See [the limits](../../docs/modules/framework/features/cli/business.md#limits).

## A loop over the orders

The nightly report (`app/support/agents/nightly-report/NightlyReport.ts`) does the same work for every item of a list. One step lists the five orders, `.each` runs the step `CheckReturned` for each one, and the report counts the orders that came back: 0 on the fakes. Each answer is kept under the order's own id with `.keyedBy('id')`, so a run that is cut off goes on with the orders left. The entry starts it daily at 6, and the living view draws the loop with the number of its items.

To try the loop under load, from `agents/`:

```sh
npx baori test --scale
```

It takes its input from `scale/nightly-report.json`, plays the report on fakes in order and then shuffled in lanes, and prints a line for each check. The checks that stop the guard in the middle of a batch (acceptance 6 and 7) may read `skipped`: with five items the run can end before the loop keeps a checkpoint. On a slow machine the loop can keep one first and the guard is stopped: acceptance 7 then reads `pass`, and acceptance 6 still reads `skipped`, as the report sends no outside action. Acceptance 5, 8 and 20 do not judge this agent and always read `skipped`, each with its reason.

## Docs

- [The framework API](../../packages/baori/api.md)
- [The module summary](../../docs/modules/acme-shop/index/summary.md)
- [Decisions made while building it](../../docs/decisions-during-build.md)
