# Entries: the ways into an agent

`agent.yaml` says which kinds an agent may be reached by (its `entry` list, a permission like `tools`). The files in `entries/` at the project root say which ways in exist and who may call them. The build refuses disagreement: a route whose kind the manifest does not list stops it, and a listed kind with no route is a warning. An agent with no route cannot be reached from outside at all.

## Writing ways in

```ts
import { entry } from 'baori'

import NightlyReport from '../app/support/agents/nightly-report/NightlyReport.js'
import OrderStatus from '../app/support/agents/order-status/OrderStatus.js'
import Refund from '../app/support/agents/refund/Refund.js'

entry.group({ prefix: 'support', by: 'api-key:support', rateLimit: '60/min', burst: 120 }, () => {
  entry(['http:/refunds', 'mcp'], Refund)
})

entry.webhook('zendesk', Refund).signedWith('zendesk')

entry.http('/order-status', OrderStatus).public()

entry.schedule(NightlyReport).daily().at(6).in('Europe/Amsterdam')
```

- `entry([...ways], Agent)` registers several ways on one line; a way is `http:/path`, `http` or `mcp`. A bare `http` is `/<agent>`, or `/<prefix>/<agent>` in a group.
- `entry.group({ prefix, by, rateLimit, burst }, body)` shares settings. `by` is `api-key` by default, `api-key:<group>`, `user`, `client` or `none`. A group by `user` or `client` needs a prefix: it is the name an issuer of `config/signin.ts` lists in its `entries`. `rateLimit` is a token bucket per caller per route: `<count>/sec`, `/min`, `/hour` or `/day` refills count tokens per span, and `burst`, a whole number at least the count, is how many calls may come at once (the count when absent, which admits what the old fixed window admitted). No route gets a limit it does not state.
- `entry.webhook(source, Agent).signedWith(connection)` registers a signed webhook at `/webhooks/<source>`, one per source; the manifest lists it as `webhook:<source>`. Add `.on('<event>', ...)` to subscribe to events the connection's package declares, one run per event; several ways in may then share a source, each with its own events. See [One run per event](../webhooks/README.md#one-run-per-event). A group gives a webhook only its rate limit, counted per source. See [Webhooks](../webhooks/README.md).
- `.repeatWindow('12 hours')` on any way in sets how long a repeated call answers the run it first started; 3 days when absent. See [Repeated calls](../idempotency/README.md).
- `.public()` marks the rare open route: no key, from this machine only. The build warns about it, and `baori build --target <name>` stops for any target but `localhost`. A rate limit on a public route stops the build, as there is no key to count. A guard started with `--allow-remote` refuses to start while an open route exists, and refuses a reload that brings one in with 422, keeping its previous routes, since a proxy on the same machine makes outside callers look local.
- `entry.schedule(Agent)` takes `daily`, `weekdays`, `mondays` to `sundays`, `hourly`, `everyMinutes(n)` (n divides 60) and `monthlyOnLastDay`, then `at(hour, minute?)` for a calendar verb, then `in(zone)`; with no zone it is UTC. A scheduled run starts with input `{}`.
- `chat` is later work: the build stops on it in `entries/`, and a manifest that lists it only warns. A `webhook:<source>` string stops the build with a sentence naming `entry.webhook`.

The build writes `.baori/entries.json`, checked against `packages/contract/schema/entries.json`. `baori entries:list` prints every way in; `--json` prints that document.

## Calling a route

A keyed call, from anywhere the guard is reachable:

```sh
curl -X POST http://127.0.0.1:4317/support/refunds \
  -H 'content-type: application/json' -H 'authorization: Bearer <your key>' \
  -d '{"id":"T-1","subject":"Refund","body":"Torn","orderId":"A-1001","customerId":"C-7"}'
```

It answers `202` with `{"runId": ...}`. No key or a wrong one answers `401` with `WWW-Authenticate: Bearer`; a key that may not call it answers `403`; a call over the bucket answers `429` with `Retry-After`, the time until the next token. The sentence never says which part failed.

A call that wants the run's output in the same answer sends `Prefer: wait=<seconds>`. See [Waiting for the output](#waiting-for-the-output).

A public local call needs no key, from this machine only: `curl -X POST http://127.0.0.1:4317/order-status -H 'content-type: application/json' -d '{"orderId":"A-1001"}'`.

A call with no `Idempotency-Key` header starts a new run. A caller that may retry sends one: a repeat with the same key and body answers the first run's id with `Idempotent-Replayed: true`, and the same key with another body is refused with 422. See [Repeated calls](../idempotency/README.md).

## MCP

`POST /mcp` speaks MCP (JSON-RPC 2.0, protocol `2025-06-18`, or `2025-11-25` with tasks for a client that asks for it). `tools/list` shows only the agents routed `mcp` that the presented key may run; `tools/call` starts a run and answers its id, checked against the key like any http call.

A client on `2025-11-25` may call a tool as a task: `tools/call` with `task` answers the task at once, its id the run id; `tasks/get` reads the run's status card from the front desk, with when the run was created and last moved on; `tasks/result` gives the tool result once the run ends, and a run still going at the wait cap is answered with an error naming the task and its follow links. A task lives one hour from the start of its run, the `ttl` every task states, whatever `ttl` the call asked for; after it the task is unknown over MCP while the run goes on and stays readable on `GET /api/runs/<runId>`. A client on `2025-06-18` gets the run id and its follow links.

## Waiting for the output

A caller of an http or MCP way in may send `Prefer: wait=<seconds>`. The guard then holds the answer until the run finishes, and answers `200` with `{"runId", "status", "output"}`; `output` is there when the run completed, and it is the output the guard checked against the agent's output schema before keeping it. A run still going when the wait runs out, such as one waiting on an approval, answers `202` with `{"runId", "follow": {"status", "events"}}` as a call that did not ask would: `status` is `/api/runs/<id>` and `events` its event stream, so no caller is left with an empty wait.

- The wait is at most the guard's cap: 25 seconds unless the operator starts the guard with `--wait-cap`, which takes at most `60s`. 25 seconds answers before the API Gateway HTTP front door cuts a call at 30 seconds. A longer ask is cut to the cap, never refused.
- One long answer is followed on the event stream: it replays from the last seq, sends a heartbeat every 5 minutes, and ends with the run.
- Only so many callers wait at once. A caller past that limit gets `202` with the run id at once.
- The wait listens for the run's own finish signal and reads the run once per signal; it never polls.
- A webhook never waits: its vendor gets its answer at once.
- `tools/call` on `POST /mcp` reads the same header, and its text answer carries the same fields.

Only the caller that started a run reads its output or status by its id: `GET /api/runs/<id>` and its event stream refuse another key with `403`, even one that may run the agent. An operator key, the dev key and a signed-in person in `approvers.json` read every run. There are no callbacks.

## Schedules

The guard fires each schedule from its clock, as the actor `{ kind: 'system', name: 'schedule:<agent>' }`. A time missed while the guard was not looking, or landing on a run of the same schedule that is still going, is skipped and shown in the run list with its reason. A daylight-saving gap fires right after it; a repeated hour fires once.

## Who started a run

Every run records its actor, shown in the view's run list and readable in a flow as `c.actor`: a named key (`api-key`), the scheduler or a webhook (`system`, as `schedule:<agent>` or `webhook:<source>`), a public call (`none`), the dev key (`dev`), a signed-in person (`user`) or an OAuth client carrying its person (`client`, with `client` naming the client id). A person's name is the issuer's name and the subject, such as `shop#00u1sara`, never an email. No input field sets it, one named `actor` included. Keys are on [the keys page](../keys/README.md).

## Signed-in callers

`config/signin.ts` names the issuers the guard trusts, every address read with `env()`:

```ts
import { defineSignIn, env } from 'baori'

defineSignIn({
  issuers: {
    shop: {
      issuer: env('SHOP_ISSUER'),
      jwks: env('SHOP_JWKS_URL'),
      audience: env('SHOP_AUDIENCE'),
      kinds: ['user', 'client'],
      entries: ['portal'],
    },
  },
  console: {
    issuer: 'shop',
    clientId: env('CONSOLE_CLIENT_ID'),
    authorize: env('SHOP_AUTHORIZE_URL'),
    token: env('SHOP_TOKEN_URL'),
    environment: env('CONSOLE_ENVIRONMENT'),
    company: env('CONSOLE_COMPANY'),
  },
})
```

Every console sign-in names the one `environment` and one `company` it is for, by `env()`, whichever issuer it uses. The issuer's ID token must carry `environment` and `company` claims equal to them, or the sign-in is refused. `baori build` refuses a console sign-in that leaves either out, so a console can never fail open across tenants.

- `user` (the trust bridge): the customer's app signs a token for the person and sends it as `Authorization: Bearer <token>`. The guard checks RS256 or ES256 only, against keys fetched only from `jwks` through a fence that reaches that one host, kept a day; `jku`, `x5u`, an embedded key, `none` and HS algorithms are refused. `iss`, `aud`, `exp` and `nbf` are checked with the five-minute tolerance, and the person is the `person` claim, `sub` when not named.
- `client`: the guard is an OAuth protected resource only. `GET /.well-known/oauth-protected-resource` names the guard's address as the resource and the issuers that sign `client` as authorization servers. The access token must be a JWT whose `aud` is the guard's public address, with a person and a client id (`client_id` or `azp`). A refusal points at the metadata in `WWW-Authenticate`. The client's token is never passed to a connector, which keeps using its own credentials.
- The console signs a person in at `/console/sign-in/start` by OIDC authorization code with PKCE; register `<public address>/console/sign-in/callback` with the issuer. A refused sign-in lands on a plain page with a link to sign in again. A signed-in approver answers from the console as the identity `approvers.json` maps under `users`. Only a person `approvers.json` maps by issuer and subject sees the console's approvals, outbox and runs; anyone else the issuer signs in gets `403` on those lists with a sentence saying `approvers.json` names no approver for them, and sees no run of any agent, even one with a `user` route. In live mode a high-risk approval needs a sign-in at most five minutes old, or the issuer's `reconfirm` seconds; the console asks for a fresh one through `/console/sign-in/start?fresh=1&return=<card path>` and brings the person back to the same card (see [approval channels](../approval-channels/README.md#re-confirming-a-high-risk-answer)).
- Egret as the console's issuer: name an issuer with `kind: 'egret'` and give the console `paneOrigin` by `env()`, beside the `environment` and `company` every console names. The console's `token` is Egret's exchange address: the guard trades the code by calling it, signed with the connector key and the attempt's secret part, and checks the identity statement for this environment and company. With a step-up gate wired, every action that changes a secret, production, a deploy, approvers, a cloud account or a person's data, and every high-risk approval answer, asks the person to confirm that one action, passkey first; the console opens the prompt by itself and resumes the action. An operator key keeps working for the CLI and each such action it performs is audited by the key's name. See [console sign-in and step-up](../../modules/guard/features/console-sign-in/business.md).
- Ten failed sign-ins a minute from one address are allowed; past them the address gets 429. SAML, an authorization server, dynamic client registration and opaque tokens are not supported yet.
