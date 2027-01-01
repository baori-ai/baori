# Connections and config: how a tool reaches a system

A driver is code that knows how to talk to a kind of system. A connection is one named, configured instance of a driver, with the names of the keys it needs. A usage names a connection: a tool declares the one connection it reaches, storage names its connection in `config/store.ts`, and memory and knowledge name theirs in `config/memory.ts` and `config/knowledge.ts` (see Usage: where memory and knowledge live). Connections are the only layer that holds credentials, and the build never writes a credential down, only the names of the env keys a connection reads.

## Declaring connections

Every outside system is declared once, in `config/connections.ts`:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  shop: { driver: 'fakes' },
  payments: { driver: 'fakes' },
  carrier: {
    driver: 'http',
    hosts: ['api.carrier.example'],
    token: env('CARRIER_TOKEN'),
  },
})
```

- A connection name is kebab-case. Its `driver` is one Baori knows: `http` (which needs `hosts`), `fakes`, `postgres` (a url read through `env()`, used by [the store](../store/README.md); one that also declares `statements`, with its plain `host` and `port`, is a [Postgres connector](../../modules/connectors/features/postgres/api.md) connection instead and needs `@baori/connector-postgres`, so one project may hold both), `mcp`, `openapi`, a model driver, or the name of an installed connector package. The tools of `mcp`, `openapi` and connector package connections are on the [connectors page](../connectors/README.md). Any other name stops the build naming the package it would be, `@baori/<driver>`; nothing is installed or imported.
- The `webhook` driver receives signed webhooks: `zendesk: { driver: 'webhook', secret: env('ZENDESK_WEBHOOK_SECRET') }`. Its `secret` is read through `env()` only, and `signatureHeader`, `timestampHeader`, `deliveryHeader` and `encoding` default to Zendesk's. See [Webhooks](../webhooks/README.md).
- `env('KEY')` and `env('KEY', fallback)` read a key, and work only in the files of `config/`. At build they give a marker naming the key. `process.env` or `env()` anywhere else in an application is a rule finding.
- Hosts are plain host names. The build lowers their case and drops a trailing dot and a default port; the guard then matches them exactly, with no wildcard.

The one-file rule: a project declares its connections in `config/connections.ts` or, when the file grows, in `config/connections/` with one connection per file. Both at once, or two files naming the same connection, stops the build naming both places.

## A tool on a connection

```ts
import { Tool, type In } from 'baori'

import type { Shop } from '../../fakes/shop.js'

export class LookupOrder extends Tool {
  static readonly connection = 'shop'

  run({ id }: In<this>) {
    return this.connection<Shop>('shop').order(id)
  }
}
```

The tool declares its connection once, and every `this.connection('<name>')` in its file must name that connection as a string literal. On fakes, `this.connection('shop')` is the export `shop` of `app/fakes/shop.ts`; a tool never imports a fake directly. The agent grants the connection in `agent.yaml` at the tool's access:

```yaml
connections: [shop:read, payments:write]
```

Read and write are separate grants: `payments:write` does not cover a tool that reads `payments`. A tool whose connection is not granted at its access stops the build naming the agent, the tool, the connection, the access and the file; a grant no tool uses is a warning. The guard applies the same rule again at execute, and in live mode lets a tool reach only its own connection's hosts.

## A slow tool

A tool whose job finishes later declares `readonly slow = true`. Its `run(input, { ticket })` gets `ticket.url` and `ticket.deadline`, starts the job, hands the url to it and returns nothing. The run waits until the job posts its answer to `ticket.url`, then goes on from its record, in this guard process or another. The deadline is 1 hour, or `deadlines.slowTool` of `baori.config.ts`, unless `.withinHours(n)` or `.withinMinutes(n)` on the flow line changes it. When it passes with no answer, the step fails and the line's own verbs retry it, hand it over or fail the run with `ticket_expired`. A slow tool may be a write: its operation settles when the job started, so a resumed run never sends it again, and a retry after the deadline goes under the same operation, so it relies on the provider honouring the idempotency key.

A job with no way to post back declares `readonly checkBack = '5m'` beside `slow = true`, and a `check(input, { ticket })` that returns the answer when the job is done, or nothing while it is not. The guard asks the check at that interval, at least 1 minute (`check-back-too-short` stops the build under it, and `check-back-not-slow` stops it on a tool that is not slow), until the step's deadline, with no backoff; the deadline still ends the wait as above. Each reminder is a one-time wake that deletes itself after firing, and it reads only its own step. The ticket stays open too: whichever answer comes first, from the ticket or from the check, is the one the run takes, once.

## What the build writes

| File                      | Holds                                                                                                                                                                 | In git |
| ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------ |
| `.baori/connections.json` | Each connection's driver, plain settings, env key names and hosts, with a format version. Never a value                                                               | No     |
| `.baori/config.d.ts`      | The connection names and env keys, so `this.connection()` is typed in the editor                                                                                      | No     |
| `.baori/pinned/`          | The pinned tool lists and recorded answers of MCP connections. See [connectors](../connectors/README.md)                                                              | Yes    |
| `.baori/approvers.json`   | Who may answer an approval from a channel, compiled from `config/approvers.ts`. See [approval channels](../approval-channels/README.md)                               | Yes    |
| `.env.example`            | Every env key `config/` names, sorted, once, with an empty value under the names that read it. Hand-written lines are dropped, and an unchanged file is not rewritten | Yes    |

A connection to a connector package that declares a `person` sign-in names only its OAuth client, `clientId` and `clientSecret` through `env()`. A `refreshToken` setting stops the build, naming `baori connect <connection>`: the guard keeps the token in its store, per installation or per end user, and never reads one from `.env`. See [signing in to a connection](../connectors/sign-in.md).

Values come from the process environment and `.env`; the process environment wins when both set a key. A `.env` that git does not ignore stops the build. Inside a git repo git decides, through `git check-ignore`; outside one the `.gitignore` patterns are read with the last match winning, so a later `!.env` counts. A secret setting must come through `env()`: the http `token`, and any header whose name contains auth, cookie, token, secret, key, password or signature. A plain value there stops the build, naming the connection, the file and the setting, never the value.

## baori doctor

```console
$ npx baori doctor
Connections, judged for live mode:
○ grey  carrier (http, not granted): CARRIER_TOKEN not set
  Fix: Set CARRIER_TOKEN in .env or the environment, then run baori doctor again.
● green  payments (fakes, granted): ready
● green  shop (fakes, granted): ready
```

A connection is green when its driver is known, every key it reads without a fallback holds a value and, for http, it states hosts. A grey row names what is missing and the one line that fixes it. doctor never prints a value, part of one or its length.

- It exits 1 when a connection an agent grants is grey, and 0 otherwise. `--fakes` only reports, and exits 0.
- `--json` prints one object: `{ doctor: 1, mode, ready, connections: [{ name, driver, state, granted, missing, fix }] }`. `doctor` is the shape's version.
- `--url` and `--key` name a running guard and an operator key for the sign-in rows; see [the CLI](../../modules/framework/features/cli/api.md).
- For a model on this machine whose address is not set, a `Local model:` line says how to start its server.
- `baori dev` prints the same table after its build, for information only, as it runs on fakes.

## Moving from baori.config.ts

Before, `baori.config.ts` held connections with a tools list each:

```ts
export default defineConfig({
  namespace: 'acme',
  connections: { shop: { tools: ['lookup-order'], hosts: [] } },
})
```

After, `baori.config.ts` holds no connections (it keeps the namespace and, per environment, settings such as memory retention), the connection moves to `config/connections.ts`, and the tool declares it:

```ts
export default defineConfig({ namespace: 'acme' })
```

A `connections` block left in `baori.config.ts`, or a `tools` list left on a connection, stops the build with a sentence saying what to move where.

## Usage: where memory and knowledge live

A knowledge set's home is the run database unless `config/knowledge.ts` (`defineKnowledgeHomes`) names a connection whose connector declares `documentHome` (store, list, update a document; the S3 and Google Drive packages do). Memory has `config/memory.ts` (`defineMemoryHomes`) and stays in the run database. `baori build` refuses a name `config/connections.ts` does not hold (`usage-unknown-connection`), a connection with no `documentHome` (`usage-no-document-home`), and any home for memory but the run database (`usage-memory-home`), and writes the choice to `.baori/usage.json`.

The guard writes each learned entry as one document in the set's folder only, carrying its reason, data and approver. An update checks the version it read (S3 ETag, Drive file version), and a changed document is a named conflict, never a retry loop. A search of a home that cannot be reached fails with a named error and answers nothing, and a waiting entry is never in an answer. The guard checks the version itself rather than sending `If-Match` (see [TD-01M80CEYERA7100SZK1R6HK5B4](../tech-debt/TD-01M80CEYERA7100SZK1R6HK5B4.md)). The proofs are `TestAHomeWritesOneDocumentAndRefusesAStaleUpdate`, `TestAnUnreachableHomeFailsSearchWithANamedError` and `TestWaitingEntriesStayHiddenOnAConnectionHome`.

## Journeys

- Add a connection: declare it in `config/connections.ts` with `env()` for its key, run `baori build` (the key appears in `.env.example` under the connection's name), set the key in `.env`, grant it in `agent.yaml`, declare it on the tool, and run `baori doctor` until its row is green.
- Migrate connections: move each connection from `baori.config.ts` to `config/connections.ts`, drop its tools list, add `static readonly connection` to each tool that used it and the grant to each agent, and build.

The Anthropic model driver is built: a connection with `driver: 'anthropic'` serves [models](../models/README.md). Later work, each a tech-debt item: the cache usage family ([TD-01M80CEWXFV5D3FV9RJSGKD7N2](../tech-debt/TD-01M80CEWXFV5D3FV9RJSGKD7N2.md)), connection dots on the living view ([TD-01M70H548W7G7P6ARKD2EFTNX0](../tech-debt/TD-01M70H548W7G7P6ARKD2EFTNX0.md)), live egress beyond the host list ([TD-01M70H54Z36AZN3H3CT0Z9SHPJ](../tech-debt/TD-01M70H54Z36AZN3H3CT0Z9SHPJ.md)) and a live-mode refusal in `baori dev` ([TD-01M70H55N7S53CZ5KQ5CHD0QBT](../tech-debt/TD-01M70H55N7S53CZ5KQ5CHD0QBT.md)).

## How connections are protected

Between Baori parts (guard, connector, peers and Egret) every connection uses TLS 1.3 with the X25519MLKEM768 key exchange, which adds a post-quantum part, and Baori's own listeners accept TLS 1.3 only. A vendor connection keeps the TLS the vendor offers, which may be TLS 1.2; Baori records what was agreed for each connection, and `baori crypto` shows it, for example "TLS 1.2, no post-quantum". A connection not used yet shows "not yet seen".
