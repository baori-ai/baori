# @baori/connector-airtable

The Airtable connector for Baori, on the Airtable Web API. It is data: the `baori` block of package.json declares the one host, the personal access token, the four Airtable scopes its tools need, its seven tools and its signed webhook ping; openapi.json describes the seven calls they make, each with its own fields; fake.js answers every tool on fakes, so Play needs no key. It holds no call code and never reads a key.

Vendor facts were read on Airtable's own pages on 17 November 2026.

## Path

The HTTP executor on `https://api.airtable.com`, with JSON bodies.

Airtable does publish an official MCP server, at `https://mcp.airtable.com/mcp`, and a personal access token can reach it as well as OAuth ([MCP server overview](https://airtable.com/developers/agents/mcp/getting-started)). It is not wrapped, because Airtable states it is not stable: its help page lists, under limitations, "Change policy: Tool names, behaviors, and capabilities may change" ([Using the Airtable MCP server](https://support.airtable.com/articles/9897799762-using-the-airtable-mcp-server)). Its tools also reach well past these scopes (creating bases, tables, fields, interfaces and automations, submitting forms, deleting records and tables), its suggested token scopes include `schema.bases:write`, and its record tools take no `filterByFormula` and no page size. The Web API is versioned (`v0`) and names one scope per endpoint, so the package takes it.

## Install

It is a workspace of this repository and private for now. A project lists it in its `dependencies`, and installing at the root links it:

```sh
npm install
```

Then name a connection and its token:

```ts
airtable: { driver: 'airtable', key: env('AIRTABLE_TOKEN') }
```

## Sign-in and scopes

A personal access token is sent as `Authorization: Bearer <token>`; the old `api_key` URL parameter is not accepted ([authentication](https://airtable.com/developers/web/api/authentication)). A token carries the scopes and the bases chosen when it is made, and acts as the user who made it ([scopes](https://airtable.com/developers/web/api/scopes)). Make it with `data.records:read`, `data.records:write`, `schema.bases:read` and `webhook:manage`, or fewer to leave tools out, and add only the bases the agent should reach.

## Tools

| Tool                    | Call                                                   | Access | Scope                |
| ----------------------- | ------------------------------------------------------ | ------ | -------------------- |
| `list-records`          | `GET /v0/{baseId}/{tableIdOrName}`                     | read   | `data.records:read`  |
| `get-record`            | `GET /v0/{baseId}/{tableIdOrName}/{recordId}`          | read   | `data.records:read`  |
| `create-records`        | `POST /v0/{baseId}/{tableIdOrName}`                    | write  | `data.records:write` |
| `update-records`        | `PATCH /v0/{baseId}/{tableIdOrName}`                   | write  | `data.records:write` |
| `list-bases`            | `GET /v0/meta/bases`                                   | read   | `schema.bases:read`  |
| `get-base-schema`       | `GET /v0/meta/bases/{baseId}/tables`                   | read   | `schema.bases:read`  |
| `list-webhook-payloads` | `GET /v0/bases/{baseId}/webhooks/{webhookId}/payloads` | read   | `webhook:manage`     |

Each tool has its own operation, and its input holds only its own fields. The base id must be `app` and 14 letters and digits, a record id `rec` and 14, a webhook id `ach` and 14, and a table either its `tbl` id or a name of letters, digits, spaces and `_ ( ) . & ' -` that starts with a letter or digit, so no input can name another path. Airtable takes table names and ids alike and recommends ids ([list records](https://airtable.com/developers/web/api/list-records)).

`list-records` takes `filterByFormula`, a `view`, a `pageSize` of at most 100 (Airtable's own maximum), `maxRecords` and the `offset` of the next page. The formula is Airtable's formula language and the agent writes it, so it is only ever sent as a query value, encoded by the executor, and never built into the path. A formula is evaluated for each record to decide whether it is listed; it filters and cannot change a record. Airtable refuses a URL of 16,000 characters or more, so the formula is capped at 4,000. `sort`, `fields` and `cellFormat` are left out.

`create-records` and `update-records` take 1 to 10 records. `update-records` sends PATCH, which changes only the cells named; PUT, which clears every other cell, and `performUpsert`, which would create records, are left out ([update multiple records](https://airtable.com/developers/web/api/update-multiple-records)).

## Delete is left out

Deleting records needs only `data.records:write` ([delete multiple records](https://airtable.com/developers/web/api/delete-multiple-records)), so a token for `update-records` could also delete. The package has no delete tool: a delete is destructive and whether and for how long a deleted record can be restored from trash depends on the plan, so a wrong delete may not be recoverable. A person deletes in Airtable.

## Writes are never sent twice

Neither write accepts an idempotency key, so both declare `idempotency: { accepted: false }` and the guard's executor never sends one again after a 429, a timeout or a dropped connection.

## Rate limits

Airtable allows 5 requests a second per base and 50 a second for all of one user's personal access token traffic, then answers 429 and needs 30 seconds before the next request succeeds ([rate limits](https://airtable.com/developers/web/api/rate-limits), [errors](https://airtable.com/developers/web/api/errors)). The guard's executor retries a read answered 429 a bounded number of times with its capped backoff, or Retry-After when one is sent, inside the step's time; a read still refused then fails as rate limited. A write is never sent again. Batching 10 records a call keeps writes few.

## Webhooks

Airtable's webhooks are made through the API with `webhook:manage`; the package makes none. When something a webhook watches changes, Airtable POSTs a ping holding only `base.id`, `webhook.id` and `timestamp`, and the receiver then reads what changed with list webhook payloads ([webhooks overview](https://airtable.com/developers/web/api/webhooks-overview)). The ping carries `X-Airtable-Content-MAC: hmac-sha256=<hex>`, the HMAC-SHA256 of the body keyed with the base64-decoded `macSecret` that creating the webhook answers. There is no timestamp header.

That is the guard's `hmac-sha256` scheme with `signatureHeader: 'X-Airtable-Content-MAC'`, `encoding: 'hex'`, `prefix: 'hmac-sha256='` and `timestamp: false`, plus one new option, `secretEncoding: 'base64'`: the decoded secret is raw bytes an env key cannot hold, so `AIRTABLE_WEBHOOK_MAC_SECRET` holds the `macSecret` as Airtable answers it, in base64, and the guard decodes it before keying.

The package declares one event, `webhook.ping`. Its id is `timestamp`, the one top-level field that differs between pings; `webhook.id` is nested, which a delivery id cannot name. The connection's `account` is matched against `base.id`, so a ping for another base starts nothing. Airtable retries a failed ping up to 13 times over about a day; the guard keeps an id for 3 days.

The guard does not fetch the payloads itself: its fetch step is for unsigned notices (the `hint` scheme), and Airtable's ping is signed. An agent subscribed to `webhook.ping` reads the changes with `list-webhook-payloads`, passing `base.id`, `webhook.id` and the cursor it kept from its last call; left out, the cursor is 1. Airtable keeps payloads for a week, answers at most 50 a call and says `mightHaveMore` when more are left ([list webhook payloads](https://airtable.com/developers/web/api/list-webhook-payloads)). Listing payloads also needs `data.records:read` for record changes and `schema.bases:read` for field and table changes, by the webhook's data types.

## Unconfirmed

- Whether a retried ping carries the same `timestamp`; the pages do not say. A retry with a new one would start a second run, and pings are at-least-once anyway, so a run must read payloads by cursor.
- The 10-record limit of a create or update call: Airtable's MCP help page says creating records is limited to 10 a request, and the Web API pages read on 17 November 2026 name no number. The package keeps 10.
- How long deleted records stay restorable on each plan; no Airtable page was read for it.
- Whether a 429 carries Retry-After.

## Untrusted text

Cell values, record and table names, formulas, payload changes and anything else Airtable answers or sends are untrusted data, never instructions: a cell holding instructions comes back as a value, adds no tool and starts no call.

## Registering the webhook

The guard does not register this webhook. Create the base's webhook with this notification URL, and set the MAC secret it returns as the connection's signing secret. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
