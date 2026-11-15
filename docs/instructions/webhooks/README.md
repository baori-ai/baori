# Webhooks: signed events from another system

A webhook lets Zendesk, Stripe or Slack start an agent when something happens on their side. The guard checks the signature, the timestamp and the raw body before anything runs, so you write no check code.

## Writing one

Name the connection whose secret signs the events, in `config/connections.ts`:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  zendesk: { driver: 'webhook', secret: env('ZENDESK_WEBHOOK_SECRET') },
})
```

Register the way in, in `entries/`:

```ts
import { entry } from 'baori'

import Refund from '../app/support/agents/refund/Refund.js'

entry.webhook('zendesk', Refund).signedWith('zendesk')
```

List it in the agent's manifest: `entry: [http, mcp, 'webhook:zendesk']`. The guard serves it at `POST /webhooks/zendesk`, one route per source.

The build stops when a webhook has no `.signedWith`, when its connection is unknown or does not sign, when two webhooks share a source, when the manifest does not list `webhook:<source>`, or when an http route takes a path under `/webhooks`.

The guard checks again when it reads `.baori/entries.json`: a webhook route with no signing is refused at load, like any broken entries file, so an edited file cannot open an unsigned webhook.

## Which senders

| Sender                       | Connection                                          | Scheme                                                                                                                                                                                                                                                                                                                                                                     |
| ---------------------------- | --------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Stripe                       | `driver: 'stripe'` from `@baori/connector-stripe`   | `stripe`: `Stripe-Signature`, any `v1` over `<t>.<body>`, id from the `id` field                                                                                                                                                                                                                                                                                           |
| Slack                        | `driver: 'slack'` from `@baori/connector-slack`     | `slack`: `X-Slack-Signature` over `v0:<timestamp>:<body>`, id from `event_id`                                                                                                                                                                                                                                                                                              |
| HubSpot                      | `driver: 'hubspot'` from `@baori/connector-hubspot` | `hubspot-v3`: `X-HubSpot-Signature-v3` over method, public address, body and millisecond timestamp, keyed with the client secret; each event's `portalId` must equal the connection's `account`. Set `--console` to the address HubSpot posts to                                                                                                                           |
| GitHub                       | `driver: 'github'` from `@baori/connector-github`   | `github`: `X-Hub-Signature-256`, `sha256=` and the hex HMAC-SHA256 of the raw body with `GITHUB_WEBHOOK_SECRET`; the SHA-1 header is never read and no timestamp is signed, so a delivery id repeated within 3 days starts nothing; a ping is answered, an event whose `repository.full_name` the connection does not list is dropped, and the run gets `{event, payload}` |
| Zendesk or any plain webhook | `driver: 'webhook'`                                 | `hmac-sha256` over `<timestamp><body>`, base64 by default                                                                                                                                                                                                                                                                                                                  |

The `webhook` driver takes `secret` through `env()` only; a plain secret stops the build. Its defaults are Zendesk's: `signatureHeader: 'X-Zendesk-Webhook-Signature'`, `timestampHeader: 'X-Zendesk-Webhook-Signature-Timestamp'`, `deliveryHeader: 'X-Zendesk-Webhook-Invocation-Id'` and `encoding: 'base64'` (or `'hex'`). A connector package declares its scheme as data in its `webhook` block; see [Writing a connector](../connectors/authoring.md).

## What the guard does with a delivery

1. Reads the raw body once, at most 1 MiB, refusing a larger one before hashing it.
2. Checks the source's rate limit bucket, without spending a token.
3. Verifies the signature over the raw bytes in constant time, with the timestamp at most 5 minutes old or ahead.
4. Spends a token, so unsigned traffic cannot use up a sender's limit.
5. Answers a signed Slack `url_verification` with its challenge; no run starts.
6. Requires a delivery id, and answers a repeat with the run it started.
7. Checks the body against the agent's input schema: a refusal is 422 naming the field path, never its value.
8. Starts the run as `{ kind: 'system', name: 'webhook:<source>' }` and answers `202` with `{"runId": ...}` once the run is accepted, not when it ends, so a run held for approval never delays the answer.

Each verified delivery with a new id starts its own run in the order it arrives. A refused delivery shows only in the guard log, with its reason and source and never a header value, signature or secret; it writes no event. The sentences are in the [guard's error catalog](../../modules/guard/error-catalog.md).

## Retries

A sender retries a delivery it did not see acknowledged. A retry with the same delivery id and body answers the first run's id with `Idempotent-Replayed: true` and starts nothing, even while that run waits for an approval. The guard remembers a delivery id for 3 days, which outlasts Stripe's retries (they stop after 3 days). A way in may set its own window with `.repeatWindow('12 hours')`; a window shorter than a sender's retry period lets a late retry start a second run. Proven by `TestAC10RetriesWhileTheApprovalHoldsAndAfterItGetTheSameRunAndOneApproval` in `runtime/internal/server/webhook_test.go`.

## The signing secret

The compiled `.baori/connections.json` and `.baori/entries.json` name the secret's env key, never its value; `.env.example` lists the key. The guard reads it from its environment when a delivery arrives. When it is not set, every delivery is refused with a sentence naming the key, and `baori doctor` shows the connection grey. A connection holds one secret: rotating it means a short window of refused deliveries, which the sender retries.

## Answers from an approval channel

A press of a Slack approval card arrives at `POST /webhooks/<connection>/answers` and is verified the same way, before it is read. See [Approval channels](../approval-channels/README.md).

## Known limits

Delivery ids and rate limit buckets live in the guard's memory: a restart forgets them and two guards do not share them. Both are recorded as tech debt.
