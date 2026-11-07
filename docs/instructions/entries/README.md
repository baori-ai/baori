# Entries: the ways into an agent

`agent.yaml` says which kinds an agent may be reached by (its `entry` list, a permission like `tools`). The files in `entries/` at the project root say which ways in exist and who may call them. The build refuses disagreement: a route whose kind the manifest does not list stops it, and a listed kind with no route is a warning. An agent with no route cannot be reached from outside at all.

## Writing ways in

```ts
import { entry } from 'baori'

import NightlyReport from '../app/support/agents/nightly-report/NightlyReport.js'
import OrderStatus from '../app/support/agents/order-status/OrderStatus.js'
import Refund from '../app/support/agents/refund/Refund.js'

entry.group({ prefix: 'support', by: 'api-key:support', rateLimit: '60/min' }, () => {
  entry(['http:/refunds', 'mcp'], Refund)
})

entry.http('/order-status', OrderStatus).public()

entry.schedule(NightlyReport).daily().at(6).in('Europe/Amsterdam')
```

- `entry([...ways], Agent)` registers several ways on one line; a way is `http:/path`, `http` or `mcp`. A bare `http` is `/<agent>`, or `/<prefix>/<agent>` in a group.
- `entry.group({ prefix, by, rateLimit }, body)` shares settings. `by` is `api-key` by default, `api-key:<group>` or `none`. `rateLimit` is a fixed window per key per route: `<count>/sec`, `/min`, `/hour` or `/day`.
- `.public()` marks the rare open route: no key, from this machine only. The build warns about it, and `baori build --target <name>` stops for any target but `localhost`. A rate limit on a public route stops the build, as there is no key to count. A guard started with `--allow-remote` refuses to start while an open route exists, and refuses a reload that brings one in with 422, keeping its previous routes, since a proxy on the same machine makes outside callers look local.
- `entry.schedule(Agent)` takes `daily`, `weekdays`, `mondays` to `sundays`, `hourly`, `everyMinutes(n)` (n divides 60) and `monthlyOnLastDay`, then `at(hour, minute?)` for a calendar verb, then `in(zone)`; with no zone it is UTC. A scheduled run starts with input `{}`.
- `webhook` and `chat` are later work: the build stops on them in `entries/`, and a manifest that lists them only warns.

The build writes `.baori/entries.json`, checked against `packages/contract/schema/entries.json`. `baori entries:list` prints every way in; `--json` prints that document.

## Calling a route

A keyed call, from anywhere the guard is reachable:

```sh
curl -X POST http://127.0.0.1:4317/support/refunds \
  -H 'content-type: application/json' -H 'authorization: Bearer <your key>' \
  -d '{"id":"T-1","subject":"Refund","body":"Torn","orderId":"A-1001","customerId":"C-7"}'
```

It answers `202` with `{"runId": ...}`. No key or a wrong one answers `401` with `WWW-Authenticate: Bearer`; a key that may not call it answers `403`; a call over the window answers `429` with `Retry-After`. The sentence never says which part failed.

A public local call needs no key, from this machine only: `curl -X POST http://127.0.0.1:4317/order-status -H 'content-type: application/json' -d '{"orderId":"A-1001"}'`.

Every call starts a new run. A caller that retries a refund after a timeout starts a second run and can refund twice; protection against a repeated call is later work.

## MCP

`POST /mcp` speaks MCP (JSON-RPC 2.0, protocol `2025-06-18`). `tools/list` shows only the agents routed `mcp` that the presented key may run; `tools/call` starts a run and answers its id, checked against the key like any http call.

## Schedules

The guard fires each schedule from its clock, as the actor `{ kind: 'system', name: 'schedule:<agent>' }`. A time missed while the guard was not looking, or landing on a run of the same schedule that is still going, is skipped and shown in the run list with its reason. A daylight-saving gap fires right after it; a repeated hour fires once.

## Who started a run

Every run records its actor, shown in the view's run list and readable in a flow as `c.actor`: a named key (`api-key`), the scheduler (`system`), a public call (`none`) or the dev key (`dev`). Keys are on [the keys page](../keys/README.md).
