# @baori/connector-gohighlevel

The GoHighLevel connector for Baori. It is data: the `baori` block of package.json declares the host, the key, the scopes, the signed events and each tool; openapi.json describes the operations; fake.js answers every tool on fakes, so Play needs no key and no account. It holds no call code and never reads a key.

## Path

The HTTP executor on HighLevel's API v2. HighLevel's own MCP server serves only the AI clients it names, through HighLevel's own sign-in, with no Private Integration token, so the guard cannot hold its sign-in (ruling D-01M7JCF5V1WEY71WEWS4FRZ1Q8). The package calls API v2 at `https://services.leadconnectorhq.com` with a sub-account Private Integration token as a Bearer key, and every call carries `Version: 2021-07-28`.

## Install

It is a workspace of this repository and private for now. A project lists it in its `dependencies`, and installing at the root links it:

```sh
npm install
```

Then name a connection of driver `gohighlevel`, with the token read from the environment and `account` set to the sub-account's location id:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  gohighlevel: {
    driver: 'gohighlevel',
    key: env('GOHIGHLEVEL_TOKEN'),
    account: 've9EPM428h8vShlRW1KT',
  },
})
```

Make the Private Integration in the sub-account, not the agency, and give it exactly the three scopes below. A sub-account token reaches its own location only; the search tools take that location id as `locationId` or `location_id`, and HighLevel refuses another.

## Tools

| Tool                   | Access | Scope                    | What it does                                                                                     |
| ---------------------- | ------ | ------------------------ | ------------------------------------------------------------------------------------------------ |
| `get-contact`          | read   | `contacts.readonly`      | Reads one contact by its id.                                                                     |
| `search-contacts`      | read   | `contacts.readonly`      | Finds a location's contacts by words of at most 75 characters, up to 500 a page, 10,000 at most. |
| `get-opportunity`      | read   | `opportunities.readonly` | Reads one opportunity and its contact.                                                           |
| `search-opportunities` | read   | `opportunities.readonly` | Finds a location's opportunities by words, pipeline, stage, contact or status, up to 100 a page. |
| `create-contact`       | write  | `contacts.write`         | Creates one contact in the location.                                                             |
| `update-contact`       | write  | `contacts.write`         | Changes names, email, phone, company or source of one contact; never its tags.                   |
| `create-note`          | write  | `contacts.write`         | Saves a note on one contact.                                                                     |
| `add-tags`             | write  | `contacts.write`         | Adds tags to one contact and keeps the tags it has.                                              |

`search-contacts` is a POST that only queries, marked `query: true`. `GET /contacts/` is deprecated by HighLevel and is not used. `update-contact` takes no tags, since HighLevel replaces every tag a contact has with the list it is sent; `add-tags` adds instead. Ids are plain words before they enter a path. HighLevel takes no idempotency key, so every write waits for its approval and a write whose answer is lost is reported as unknown and never sent again. There is no opportunity write: `opportunities.write` is not asked for.

Every answer is HighLevel's or the customer's own text and is untrusted: a note that holds instructions can neither add a tool nor start a write.

## Rate limits

100 requests in 10 seconds and 200,000 a day per location, with one daily count shared by every Private Integration of the location. A 429 carries no Retry-After, so the guard reads the rate limit headers: when `X-RateLimit-Daily-Remaining` is 0 it names the wait of `X-RateLimit-Daily-Reset`, otherwise the window of `X-RateLimit-Interval-Milliseconds`, and the call is not retried in a loop.

## Webhooks

HighLevel signs each delivery under the guard's `ed25519` scheme: `X-GHL-Signature` is the base64 Ed25519 signature of the body, checked against HighLevel's published public key, which the package holds as its default. A project that must use another key sets it, PEM or base64, in `GOHIGHLEVEL_WEBHOOK_PUBLIC_KEY`. The legacy `X-WH-Signature` (RSA) is deprecated from 1 September 2026 and is never read. HighLevel signs no timestamp, so no clock refuses a delivery; it retries up to 12 times, and the guard starts one run per `webhookId`. A signed delivery with no `webhookId` is refused. Each event's `locationId` must equal the connection's `account`; an event from another location, or any event on a connection with no account, starts nothing.

## Events

```ts
entry.webhook('gohighlevel-leads', FollowUp).signedWith('gohighlevel').on('ContactCreate')
```

| Event                     | What happened                                   |
| ------------------------- | ----------------------------------------------- |
| `ContactCreate`           | A contact was created.                          |
| `ContactUpdate`           | A contact was changed.                          |
| `ContactTagUpdate`        | A contact's tags changed.                       |
| `NoteCreate`              | A note was added to a contact.                  |
| `OpportunityCreate`       | An opportunity was created.                     |
| `OpportunityStageUpdate`  | An opportunity moved to another pipeline stage. |
| `OpportunityStatusUpdate` | An opportunity's status changed.                |

The names are HighLevel's, verbatim. The type is read from `type` and the event's id from `webhookId`; each body is flat, with `type`, `locationId` and `id`. The fake exports a sample of each under `events`. Subscribing to these events in HighLevel is a manual step.

## Vendor facts

Read on HighLevel's own pages on 16 November 2026.

- Host, Bearer token and `Version: 2021-07-28`; Private Integration tokens: [Private Integrations](https://marketplace.gohighlevel.com/docs/Authorization/PrivateIntegrationsToken/index.html).
- Operations and their scopes (`contacts.readonly`, `contacts.write`, `opportunities.readonly`), and `GET /contacts/` marked deprecated: HighLevel's OpenAPI descriptions at https://github.com/GoHighLevel/highlevel-api-docs (`apps/contacts.json`, `apps/opportunities.json`).
- Contact search body `locationId`, `pageLimit` up to 500, `page`, `query` up to 75 characters, 10,000 results by page; answer `contacts` and `total`: [Search Contacts](https://marketplace.gohighlevel.com/docs/ghl/contacts/search-contacts-advanced).
- Rate limits and their headers, no Retry-After on a 429: [Rate Limits](https://marketplace.gohighlevel.com/docs/other/rate-limits).
- Ed25519 signing, the published key, the RSA deprecation, 12 retries and deduplication on `webhookId`: [Webhook Integration Guide](https://marketplace.gohighlevel.com/docs/webhook/WebhookIntegrationGuide).

Unconfirmed, held as found and never guessed:

1. Whether every delivery carries `webhookId`. The guide's example and its deduplication read it; a delivery without one is refused.
2. Whether the signed bytes are exactly the raw body. HighLevel's own example verifies `JSON.stringify(req.body)`, a re-serialised body; the guard verifies the raw bytes it received.
3. Whether a Private Integration, rather than a Marketplace app, receives signed webhooks.

Run `test/connector-gohighlevel-smoke.test.ts` from the repository with `GOHIGHLEVEL_SMOKE_TOKEN` and `GOHIGHLEVEL_SMOKE_LOCATION` set. It reads only: one contact search page of one. It is not registered without its token.

## Check it

Run `npm test`. It runs the Baori connector suite on this folder and the package's own tests.

More: [the GoHighLevel page of the Connectors module](../../docs/modules/connectors/features/gohighlevel/technical.md).

## Registering the webhook

The guard does not register this webhook. In the marketplace app's Advanced Settings, Webhooks section, paste this URL against the events below. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
