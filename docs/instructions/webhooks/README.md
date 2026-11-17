# Webhooks: signed events from another system

A webhook lets Zendesk, Stripe, HubSpot, GitHub or Slack start an agent when something happens on their side. The guard checks the signature, the timestamp and the raw body before anything runs, so you write no check code.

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

The build stops when a webhook has no `.signedWith`, when its connection is unknown or does not sign, when two webhooks share a source and are not each subscribed to their own events with `.on`, when the manifest does not list `webhook:<source>`, or when an http route takes a path under `/webhooks`.

The guard checks again when it reads `.baori/entries.json`: a webhook route with no signing is refused at load, like any broken entries file, so an edited file cannot open an unsigned webhook.

## One run per event

A connector package declares the events its vendor sends, each with its shape (see [Writing a connector](../connectors/authoring.md)). Subscribe a way in to the ones an agent handles with `.on`, and each event starts its own run:

```ts
entry.webhook('hubspot-leads', FollowUp).signedWith('hubspot').on('contact.creation')
entry
  .webhook('hubspot-leads', DealWatch)
  .signedWith('hubspot')
  .on('deal.creation', 'deal.propertyChange')
```

Several ways in may share a source when one connection signs them all and each names its events; one of them may have no `.on`. The build stops on an event the package does not declare (`entry-undeclared-event`) and on an event routed to one agent twice (`entry-event-twice`).

For a delivery to such a source the guard:

1. Verifies the signature over the raw body first, exactly as below. Nothing is split before it passes, so an altered body starts nothing.
2. Refuses more than 100 events in one delivery whole, with 413.
3. Splits the body into events: an array into one event per item, any other body into one event. Each event's type, id and time are read where the package says, and an event with no id or from another account refuses the delivery as a plain one does.
4. Gives each event to every route subscribed to its type, checked against the shape that route holds. A field the vendor adds later passes. An event that does not fit its shape, or that no route subscribes to, starts nothing and is logged by source, type and id.
5. Starts one run per event and route with `{ event, occurredAt }`, the event and when it happened as an RFC 3339 time, or the time the delivery came when the event names none. A GitHub run gets `{ event, payload, occurredAt }`, the type such as `issues.opened` and the payload. A route with no `.on` on the same source gets the delivery as before, a HubSpot batch as `{ events }`.
6. Keeps each run under its own repeat key, the source, connection, agent and the vendor's event id, so a resent delivery starts nothing again and a resent batch with one new event starts only that one. Two copies arriving at once start each run once.
7. Answers `202` with `{"runIds": [...]}`, marked `Idempotent-Replayed: true` when every run was started by an earlier delivery; `200` with `{"runIds": []}` when no event starts a run; and `503` when a run could not be started or recorded, so the sender resends and only the missing runs start.

Proven by `TestAC45AC57ThreeEventsStartARunEachPerSubscribedRouteAndThePlainRouteKeepsItsEvents`, `TestAC46AReplayedDeliveryStartsNothingAndAnswersTheFirstRunIDsMarkedReplayed`, `TestAC48OneNewEventInAReplayStartsOneRunPerRouteAndTwoAtOnceStartNothingExtra`, `TestAC49ARunThatCannotBeRecordedAnswers503AndTheResendStartsOnlyTheMissingRuns`, `TestAC50AMalformedOrUnsubscribedEventIsLoggedAndADeliveryNoRouteTakesIs200` and `TestAC51AC53AnOversizedOrAlteredDeliveryStartsNoRun` in `runtime/internal/server/door_events_test.go`.

Telling the vendor to send these events stays a manual step: subscribe the HubSpot app, create the Zendesk webhook, choose the GitHub webhook's events or add the Stripe endpoint in each vendor's own settings, pointed at `POST /webhooks/<source>`. Each package's README names where.

## Which senders

| Sender                       | Connection                                                  | Scheme                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| ---------------------------- | ----------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Stripe                       | `driver: 'stripe'` from `@baori/connector-stripe`           | `stripe`: `Stripe-Signature`, any `v1` over `<t>.<body>`, id from the `id` field                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| Slack                        | `driver: 'slack'` from `@baori/connector-slack`             | `slack`: `X-Slack-Signature` over `v0:<timestamp>:<body>`, id from `event_id`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| HubSpot                      | `driver: 'hubspot'` from `@baori/connector-hubspot`         | `hubspot-v3`: `X-HubSpot-Signature-v3` over method, public address, body and millisecond timestamp, keyed with the client secret; each event's `portalId` must equal the connection's `account`. Set `--console` to the address HubSpot posts to                                                                                                                                                                                                                                                                                                                    |
| GitHub                       | `driver: 'github'` from `@baori/connector-github`           | `github`: `X-Hub-Signature-256`, `sha256=` and the hex HMAC-SHA256 of the raw body with `GITHUB_WEBHOOK_SECRET`; the SHA-1 header is never read and no timestamp is signed, so a delivery id repeated within 3 days starts nothing; a ping is answered, an event whose `repository.full_name` the connection does not list is dropped, and the run gets `{event, payload}`                                                                                                                                                                                          |
| Intercom                     | `driver: 'intercom'` from `@baori/connector-intercom`       | `hmac-sha256` with `algorithm: 'sha1'`: `X-Hub-Signature`, `sha1=` and the hex HMAC-SHA1 of the raw body keyed with `INTERCOM_CLIENT_SECRET`; no timestamp is signed; id from `id`, event type from `topic`                                                                                                                                                                                                                                                                                                                                                         |
| GoHighLevel                  | `driver: 'gohighlevel'` from `@baori/connector-gohighlevel` | `ed25519`: `X-GHL-Signature`, the base64 Ed25519 signature of the raw body, checked against HighLevel's published public key (the package default, overridable with `GOHIGHLEVEL_WEBHOOK_PUBLIC_KEY`); no timestamp is signed; id from `webhookId`, and each event's `locationId` must equal the connection's `account`                                                                                                                                                                                                                                             |
| Perspective                  | `driver: 'perspective'` from `@baori/connector-perspective` | `hint`: Perspective signs nothing, so no signature is checked and the rate limit still applies. The guard reads only `contactId`, refuses a body without one, dedupes on it, and starts the run with `{"contactId": "<id>"}` and nothing else; the package's `fetch` tool, `get-contact`, reads the contact before any step trusts it                                                                                                                                                                                                                               |
| Jira                         | `driver: 'jira'` from `@baori/connector-jira`               | `hmac-sha256` with `algorithm: 'sha256'`: `X-Hub-Signature`, `sha256=` and the hex HMAC-SHA256 of the raw body keyed with the admin webhook's secret in `JIRA_WEBHOOK_SECRET`; no timestamp is signed; id from the `X-Atlassian-Webhook-Identifier` header, event type from `webhookEvent`, such as `jira:issue_created`                                                                                                                                                                                                                                            |
| Linear                       | `driver: 'linear'` from `@baori/connector-linear`           | `hmac-sha256` with `algorithm: 'sha256'`, `encoding: 'hex'` and no prefix: `Linear-Signature`, the hex HMAC-SHA256 of the raw body keyed with the webhook's signing secret in `LINEAR_WEBHOOK_SECRET`; no timestamp is signed apart from the body; id from the `Linear-Delivery` header, event type from `type`, such as `Issue` or `Comment`                                                                                                                                                                                                                       |
| Shopify                      | `driver: 'shopify'` from `@baori/connector-shopify`         | `hmac-sha256` with `encoding: 'base64'` and no prefix: `X-Shopify-Hmac-Sha256`, the base64 HMAC-SHA256 of the raw body keyed with the app's client secret in `SHOPIFY_WEBHOOK_SECRET`; no timestamp is signed; id from the `X-Shopify-Webhook-Id` header, event type from the `X-Shopify-Topic` header, such as `orders/create`                                                                                                                                                                                                                                     |
| WooCommerce                  | `driver: 'woocommerce'` from `@baori/connector-woocommerce` | `hmac-sha256` with `encoding: 'base64'` and no prefix: `X-WC-Webhook-Signature`, the base64 HMAC-SHA256 of the raw body keyed with the webhook's secret in `WOOCOMMERCE_WEBHOOK_SECRET`; no timestamp is signed; id from the `X-WC-Webhook-Delivery-ID` header, event type from the `X-WC-Webhook-Topic` header, such as `order.created`                                                                                                                                                                                                                            |
| Mollie                       | `driver: 'mollie'` from `@baori/connector-mollie`           | `hint`: Mollie's classic webhook signs nothing and posts the form body `id=tr_...`, so no signature is checked and the rate limit still applies. The guard reads only `id` from the form (a hint notice whose `Content-Type` is `application/x-www-form-urlencoded` is read as a form, else as JSON), refuses a body without exactly one, dedupes on it, and starts the run with `{"id": "<id>"}` and nothing else; the package's `fetch` tool, `get-payment`, reads the payment before any step trusts it                                                          |
| Telegram                     | `driver: 'telegram'` from `@baori/connector-telegram`       | `secret-header`: Telegram signs nothing and sends back the webhook's `secret_token` in `X-Telegram-Bot-Api-Secret-Token`, which must equal `TELEGRAM_WEBHOOK_SECRET`, compared in constant time; no body or timestamp is signed, so a repeat is refused by `update_id`. An update holding `edited_message` is `message.edited`, any other `message.received`                                                                                                                                                                                                        |
| Calendly                     | `driver: 'calendly'` from `@baori/connector-calendly`       | `stripe` with `signatureHeader: 'Calendly-Webhook-Signature'`: Stripe's `t=<unix>,v1=<hex>`, the hex HMAC-SHA256 of `<t>.<body>` keyed with the webhook signing key in `CALENDLY_WEBHOOK_SIGNING_KEY`, set when the subscription is made; event type from `event`, `invitee.created` or `invitee.canceled`; id from `created_at` joined with `event`, as the invitee uri is the same in a booking and its cancel                                                                                                                                                    |
| Airtable                     | `driver: 'airtable'` from `@baori/connector-airtable`       | `hmac-sha256` with `signatureHeader: 'X-Airtable-Content-MAC'`, `encoding: 'hex'`, `prefix: 'hmac-sha256='`, `timestamp: false` and `secretEncoding: 'base64'`: the hex HMAC-SHA256 of the body keyed with the base64-decoded `macSecret` held in `AIRTABLE_WEBHOOK_MAC_SECRET`; one event, `webhook.ping`, naming only the base and the webhook; id from `timestamp`; account from `base.id`; the agent reads the changes with `list-webhook-payloads`                                                                                                             |
| Twilio                       | `driver: 'twilio'` from `@baori/connector-twilio`           | `twilio`: `X-Twilio-Signature`, the base64 HMAC-SHA1 keyed with the auth token in `TWILIO_AUTH_TOKEN` over the public address and the form fields sorted by name (a JSON body is checked by its `bodySHA256`); no timestamp is signed; id from the `I-Twilio-Idempotency-Token` header, and `AccountSid` must equal the connection's `account`; `message.status` when `MessageStatus` is present, else `message.received`. Set `--console` to the address Twilio posts to                                                                                           |
| WhatsApp                     | `driver: 'whatsapp'` from `@baori/connector-whatsapp`       | `hmac-sha256`: `X-Hub-Signature-256`, prefix `sha256=`, the hex HMAC-SHA256 of the raw body keyed with the app secret in `WHATSAPP_APP_SECRET`; no timestamp is signed; each item of `entry[].changes[].value.messages[]` and `.statuses[]` is one event, its id the `wamid`, joined with `:` and the status for a status, and `metadata.phone_number_id` must equal the connection's `account`; `message.status` when `status` is present, else `message.received`. A GET with `hub.verify_token` matching `WHATSAPP_VERIFY_TOKEN` is answered its `hub.challenge` |
| Zendesk or any plain webhook | `driver: 'webhook'`                                         | `hmac-sha256` over `<timestamp><body>`, base64 by default                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |

The `webhook` driver takes `secret` through `env()` only; a plain secret stops the build. Its defaults are Zendesk's: `signatureHeader: 'X-Zendesk-Webhook-Signature'`, `timestampHeader: 'X-Zendesk-Webhook-Signature-Timestamp'`, `deliveryHeader: 'X-Zendesk-Webhook-Invocation-Id'` and `encoding: 'base64'` (or `'hex'`). A connector package declares its scheme as data in its `webhook` block; see [Writing a connector](../connectors/authoring.md). A package on `hmac-sha256` may also name `signatureHeader`, `encoding`, `algorithm` (`sha256`, the default, or `sha1`), `prefix` (text before the signature, such as `sha1=`) and `timestamp: false` for a vendor that signs the raw body alone, whose repeats are then refused by delivery id only. `secretEncoding: 'base64'` keys the HMAC with the decoded bytes of a base64 secret, for a vendor such as Airtable whose key is raw bytes an env key cannot hold. `sha1` is named only by a package whose vendor offers nothing stronger, and its README says so; the `github` scheme never reads a SHA-1 signature. A package on `stripe` may name `signatureHeader` for a vendor that writes Stripe's `t=`, `v1=` form under its own header, as Calendly does; left out, it reads `Stripe-Signature`.

## What the guard does with a delivery

1. Reads the raw body once, at most 1 MiB, refusing a larger one before hashing it.
2. Checks the source's rate limit bucket, without spending a token.
3. Verifies the signature over the raw bytes in constant time, with the timestamp at most 5 minutes old or ahead.
4. Spends a token, so unsigned traffic cannot use up a sender's limit.
5. Answers a signed Slack `url_verification` with its challenge; no run starts.
6. Requires a delivery id, and answers a repeat with the run it started.
7. Checks the body against the agent's input schema: a refusal is 422 naming the field path, never its value.
8. Starts the run as `{ kind: 'system', name: 'webhook:<source>' }` and answers `202` with `{"runId": ...}` once the run is accepted, not when it ends, so a run held for approval never delays the answer.

Each verified delivery with a new id starts its own run in the order it arrives. A HubSpot batch to a source with no `.on` route starts one run with `{ events }`, and more than 100 events are refused with 413. A source with `.on` routes is read as [One run per event](#one-run-per-event) says. A refused delivery shows only in the guard log, with its reason and source and never a header value, signature or secret; it writes no event. The sentences are in the [guard's error catalog](../../modules/guard/error-catalog.md).

## Retries

A sender retries a delivery it did not see acknowledged. A retry with the same delivery id and body answers the first run's id with `Idempotent-Replayed: true` and starts nothing, even while that run waits for an approval. The guard remembers a delivery id for 3 days, which outlasts Stripe's retries (they stop after 3 days). A way in may set its own window with `.repeatWindow('12 hours')`; a window shorter than a sender's retry period lets a late retry start a second run. Proven by `TestAC10RetriesWhileTheApprovalHoldsAndAfterItGetTheSameRunAndOneApproval` in `runtime/internal/server/webhook_test.go`.

## The signing secret

The compiled `.baori/connections.json` and `.baori/entries.json` name the secret's env key, never its value; `.env.example` lists the key. The guard reads it from its environment when a delivery arrives. When it is not set, every delivery is refused with a sentence naming the key, and `baori doctor` shows the connection grey. A connection holds one secret: rotating it means a short window of refused deliveries, which the sender retries.

## Answers from an approval channel

A press of a Slack approval card arrives at `POST /webhooks/<connection>/answers` and is verified the same way, before it is read. See [Approval channels](../approval-channels/README.md).

## Known limits

Delivery ids and rate limit buckets live in the guard's memory: a restart forgets them and two guards do not share them. Both are recorded as tech debt.
