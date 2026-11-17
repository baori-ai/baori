# @baori/connector-whatsapp

The WhatsApp connector for Baori, on the WhatsApp Business Platform: Meta's WhatsApp Cloud API. It is data: the `baori` block of package.json declares the host, the system user access token, the messaging permission, the signed message webhooks and its three tools; openapi.json describes the one Cloud API call they make, once per tool with that tool's own fields; fake.js answers every tool on fakes, so Play needs no key. It holds no call code and never reads a key.

Vendor facts were read on Meta's own pages on 17 November 2026.

## Path

The HTTP executor on the Graph API at `https://graph.facebook.com/v26.0/{phone_number_id}/messages`, with a system user access token as a Bearer token and JSON bodies ([Message API](https://developers.facebook.com/documentation/business-messaging/whatsapp/reference/whatsapp-business-phone-number/message-api), [access tokens](https://developers.facebook.com/documentation/business-messaging/whatsapp/access-tokens)).

The Graph version is pinned to `v26.0`, the newest version on Meta's version table, released 29 July 2026 with no expiry set ([Graph API changelog](https://developers.facebook.com/docs/graph-api/changelog/versions/)). Meta's WhatsApp examples already name `v27.0`, which the table does not list yet, so the package keeps the listed version.

Meta has an official MCP server for WhatsApp, the WhatsApp Business Tools MCP at `https://mcp.facebook.com/whatsapp_business_tools`, and it does not fit ([WhatsApp Business Tools MCP](https://developers.facebook.com/documentation/mcp/whatsapp-business-tools-mcp)). It is a beta whose tool set may change, it signs in only with a Meta developer account over OAuth, never a service or API key, and its tools reach far past messaging: phone number registration, templates, webhooks and payments. So the package takes the Cloud API, whose one call it can name.

## Install

It is a workspace of this repository and private for now. A project lists it in its `dependencies`, and installing at the root links it:

```sh
npm install
```

Then name a connection of driver `whatsapp`:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  whatsapp: {
    driver: 'whatsapp',
    key: env('WHATSAPP_ACCESS_TOKEN'),
    account: '106540352242922',
  },
})
```

The `account` setting is the business phone number id. Every call names it in its path, and the build fixes the `phone_number_id` input of every tool to it, as the Twilio package fixes its Account SID, so no call sends from another number. The same setting refuses a webhook event whose `metadata.phone_number_id` names another number.

## Scopes

The token needs `whatsapp_business_messaging`, which Meta says is "needed to send any type of message to WhatsApp users, and to receive incoming message and message status webhooks" ([permissions](https://developers.facebook.com/documentation/business-messaging/whatsapp/permissions)). Every tool needs only that.

`whatsapp_business_management` covers templates, phone numbers, analytics and account webhooks. No tool needs it, so the package does not name it. Subscribing the app to the WhatsApp Business account is a one-time step in the App Dashboard or with a separate token, outside the guard.

## Tools

| Tool            | Access | Scope                         | What it does                                                         |
| --------------- | ------ | ----------------------------- | -------------------------------------------------------------------- |
| `send-text`     | write  | `whatsapp_business_messaging` | Sends a free-form text to one person, inside the 24-hour window.     |
| `send-template` | write  | `whatsapp_business_messaging` | Sends an approved template with text parameters to one person.       |
| `mark-read`     | write  | `whatsapp_business_messaging` | Marks a received message, and the earlier ones in its chat, as read. |

All three are `POST /{phone_number_id}/messages`. A tool's `required` list can only add fields to an operation, never take one away, so one shared operation would let `mark-read` send a message and `send-text` send a template. So, as the Shopify package names its one GraphQL address, each tool has its own operation on the path with a fragment after `#` (`/{phone_number_id}/messages#text`, `#template` and `#read`), which no request sends. Each operation's body takes only its tool's fields and refuses any other: `send-text` takes a text, `send-template` a template, and `mark-read` only `status` and `message_id`. They share one permission and are all writes, so none reaches wider than its purpose or its scope.

A free-form text is delivered only inside the 24-hour customer service window that opens when the person last messaged or called the number; outside it, Meta answers error `131047` and only a template is delivered ([send messages](https://developers.facebook.com/documentation/business-messaging/whatsapp/messages/send-messages)). A text is at most 4096 characters ([text messages](https://developers.facebook.com/documentation/business-messaging/whatsapp/messages/text-messages)). A read receipt takes the `wamid` of a received message ([mark messages as read](https://developers.facebook.com/documentation/business-messaging/whatsapp/messages/mark-message-as-read)).

The input sends to one person only (`recipient_type` is `individual`), takes template parameters of type `text` only, and names no media or link, so Meta fetches no address an agent chose.

No media tool. Meta's media URL is on another host, lasts five minutes and is downloaded with the token ([media](https://developers.facebook.com/documentation/business-messaging/whatsapp/business-phone-numbers/media)); reading only the URL gives the agent nothing it can open, and downloading it would widen the hosts and return binary content.

## Sending

The Cloud API documents no idempotency key on messages, so every tool declares `idempotency: { accepted: false }`, as Twilio's `send-sms` does: a send whose answer is lost parks with its outcome unknown, and is never sent again.

## Rate limits

Meta's limits ([about the platform](https://developers.facebook.com/documentation/business-messaging/whatsapp/about-the-platform), [throughput](https://developers.facebook.com/documentation/business-messaging/whatsapp/throughput), [messaging limits](https://developers.facebook.com/documentation/business-messaging/whatsapp/messaging-limits)):

- Throughput is 80 messages per second per number by default, up to 1,000 by automatic upgrade.
- A number may message one person once every 6 seconds; more answers `131056`.
- Messaging limits cap the unique people reached outside a window in a moving 24 hours: 250, then 2,000, 10,000, 100,000 or unlimited.

The throttling codes are `4` (app call limit), `80007` (account limit), `130429` (throughput) and `131056` (pair limit) ([error codes](https://developers.facebook.com/documentation/business-messaging/whatsapp/support/error-codes)). Meta says to handle errors by `code`, not HTTP status. Every tool is a write that is never retried, so a throttled send fails once with Meta's code in its sentence, and the agent or person decides when to send again.

## Webhooks

Meta signs every delivery with `X-Hub-Signature-256: sha256=<hex>`, the HMAC-SHA256 of the raw body keyed with the app secret ([create a webhook endpoint](https://developers.facebook.com/documentation/business-messaging/whatsapp/webhooks/create-webhook-endpoint)). The package uses the `hmac-sha256` scheme with that header, prefix `sha256=`, hex encoding and no timestamp, keyed by `WHATSAPP_APP_SECRET`.

Meta nests its events at `entry[].changes[].value.messages[]` and `entry[].changes[].value.statuses[]`, up to 1000 in one delivery. The webhook's `items` names that path and those lists, so the door reads each item as one event carrying its `metadata` and `contacts`. An item with a `status` is `message.status`; one without is `message.received`. A delivery with nothing in those lists is answered 200 and starts nothing.

There is no delivery id header. A message's id is its `wamid`; a status carries the `wamid` of the message it reports, the same for sent, delivered and read, so its id is the `wamid` joined with its status, such as `wamid.X:delivered`. A plain route gets the delivery's events once each, its id the ids joined, as HubSpot batches are read.

Meta checks the callback once with a GET carrying `hub.mode=subscribe`, `hub.verify_token` and `hub.challenge`. The guard answers the challenge as plain text only when the token matches `WHATSAPP_VERIFY_TOKEN`, and answers anything else 404.

Meta retries a delivery not answered 200 for up to 7 days, and the door's repeat keys make each retry start nothing new ([webhooks](https://developers.facebook.com/documentation/business-messaging/whatsapp/webhooks/overview)).

## Untrusted text

Every message text and profile name is the sender's own and is untrusted: a text that holds instructions can neither add a tool nor start a write.

## Unconfirmed

- Whether Meta treats the door's 202 for a delivery that starts runs as received; its pages say to answer 200. A retry is answered from the repeat record and starts nothing.
- Whether the HTTP status of a throttled send is 400, 429 or another; Meta documents the codes only.
- The longest template parameter Meta takes; the package bounds each at 1024 characters.

## Check it

```sh
npm test --workspace packages/connector-whatsapp
```

## Docs

See [Connectors](../../docs/instructions/connectors/README.md) and [Writing a connector](../../docs/instructions/connectors/authoring.md).

## Registering the webhook

The guard does not register this webhook. Set this callback URL on the Meta app's WhatsApp webhook and subscribe to the messages field. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
