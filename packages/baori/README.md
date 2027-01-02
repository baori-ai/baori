# baori

Steps, agents and `agent.yaml`: the framework for production AI agents. You write short step classes, chain them in an agent's `flow()`, and compile the agent into the plan the runtime runs and the living view draws. A wrong wiring stops the compile with one sentence that says the fix.

## Install

```sh
npm create baori my-app -- --example support-triage
```

makes a new project; [create-baori](../create-baori/README.md) says more. To add Baori to a project you have:

```sh
npm install baori zod
```

The guard and the deploy program come with it, ready to run, on macOS and Linux (arm64 and x64; Alpine and WSL use the Linux ones). From version 0.2.0 on, an install needs no Go and no clone. Upgrade all Baori packages together: they are released as one tested set, and upgrading only one can leave two copies of the contract in your project.

Baori needs Node 26 or later: the compiler runs mappings in a `node --permission` child that loads TypeScript through Node's own type stripping, and the packages that check signatures support 26.

## Example

```ts
import { z } from 'zod'

import { Agent, Tool, type AgentFlow, type In } from 'baori'

export class LookupOrder extends Tool {
  readonly key = 'order'
  readonly input = z.strictObject({ orderId: z.string() })
  readonly output = z.object({ id: z.string(), total: z.number() })

  run({ orderId }: In<this>): { id: string; total: number } {
    return { id: orderId, total: 140 }
  }
}

export default class OrderStatus extends Agent {
  readonly input = z.strictObject({ orderId: z.string() })
  readonly output = z.object({ total: z.number() })

  flow(): AgentFlow {
    return this.step(LookupOrder).stopUnless((c) => c.order.total > 0)
  }
}
```

Compile it from the project folder, where `app/agents/order-status/OrderStatus.ts` holds the agent and `app/agents/order-status/agent.yaml` declares `lookup-order: read`:

```ts
import { compileAgent } from 'baori'

const plan = await compileAgent({ root: process.cwd(), agent: 'order-status' })
```

`compileAgent` returns the whole plan, or throws one `BuildError`; it never returns a partial plan. This agent sits directly under `app/agents/`, so its plan has no `module` key. Mappings, conditions, `show` and message functions are evaluated in a separate `node --permission` process that can read the project and its packages and nothing else.

## Run it on fakes

```ts
import { startWorker } from 'baori/worker'
import { AI } from 'baori/testing'

AI.fake(ClassifyTicket, { type: 'refund' })
const worker = await startWorker({ root: process.cwd(), plan, port: 0 })
```

`baori/testing` holds `AI.fake`, `Tool.fake`, `Agent.fake` and `resetFakes`. `startWorker` from `baori/worker` answers the guard on `127.0.0.1:4318` by default, on one compiled plan or several, and returns `{ url, stop, exited }`. Project code runs in a sealed process with no network, no child process and no key. Node describes its permission model as a seat belt for trusted code, not a guarantee against malicious code, so this is not a promise of "no external effects". The worker's port is unauthenticated, and live mode must not ship on it. `baori dev` starts the guard and the worker together. [api.md](./api.md) names the limits.

## The command

`baori build` writes each agent's plan to `.baori/plans/`. `baori dev` also starts the guard and the worker on fakes and prints a command to start a run. Both run from a project's folder. Dev starts the guard that `npm install` brought, after it has checked it. A symlinked install stops `baori build` with `ERR_ACCESS_DENIED`. Mac and Linux only. Two limits: `kill -9` on `baori dev` runs no exit hook and leaves its guard running, and npm does not pass SIGHUP on, so a SIGHUP sent to the `npm run dev` process alone leaves dev, its guard and its worker running. `baori release` writes the signed release bundle, `baori policy:send` sends the trust policy to your runtime, and `baori case:add` and `baori erase case` keep and remove real cases. See [the CLI](../../docs/modules/framework/features/cli/api.md).

## Docs

- [api.md](./api.md): every export, verb and modifier.
- [The error catalog](../../docs/modules/framework/error-catalog.md): every build error with its cause and its fix.
- [The first-slice design](../../docs/design/first-slice-v3.md).
