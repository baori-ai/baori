# @baori/connector-zendesk

The Zendesk connector for Baori. It is data: the baori block of package.json declares the sign-in, the scopes, the env key names and each tool; openapi.json describes the ticket operations; fake.js answers every tool on fakes, so Play needs no key and no account. It holds no call code and never reads a key.

## Install

Install it in your project:

```sh
npm install @baori/connector-zendesk
```

Then name a connection of driver `zendesk`:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  'zendesk-tickets': {
    driver: 'zendesk',
    site: 'acme-shop.zendesk.com',
    clientId: env('ZENDESK_CLIENT_ID'),
    clientSecret: env('ZENDESK_CLIENT_SECRET'),
  },
})
```

`site` is the account's own host: one name of letters, digits and hyphens followed by `.zendesk.com`. The build fills it into the API address and the sign-in addresses, and the connection may reach that host and no other. `statuses` may list the ticket states an agent may set, from `new`, `open`, `pending`, `hold`, `solved` and `closed`; left out, it is every state but `closed`.

## Tools

| Tool                   | Access | Scope           | What it does                                                                                       |
| ---------------------- | ------ | --------------- | -------------------------------------------------------------------------------------------------- |
| `get-ticket`           | read   | `tickets:read`  | Reads one ticket and its requester.                                                                |
| `list-ticket-comments` | read   | `tickets:read`  | Reads a page of at most 100 comments, oldest first, with the cursor of the next page.              |
| `search-tickets`       | read   | `read`          | Searches tickets by status, requester email, words, created since and updated since, newest first. |
| `add-comment`          | write  | `tickets:write` | Adds an internal note, or a public reply when the step sets `public: true`.                        |
| `update-status`        | write  | `tickets:write` | Sets a ticket's status to one of the states the connection allows.                                 |

`search-tickets` needs the broad `read` scope, because Zendesk names no resource scope for its search address. That scope also lets the token read users, organizations and settings. The guard sends only the search address, and the query always starts with `type:ticket`: no input takes a colon, a quote, an angle bracket or a leading minus, so no filter can widen it.

The first public reply to a customer starts with "This is an AI agent, not a person." An internal note never does, and does not count as having told them.

Both writes say Zendesk takes no idempotency key, so a write whose answer is lost is never sent again on its own.

## Sign-in

A person signs in once with their own Zendesk account through the guard's hosted sign-in: authorization code with an S256 PKCE challenge and a state. The token requests carry the declared scopes (`tokenScope`), since Zendesk's token address asks for them. A renewal rotates both tokens (`rotatesRefresh`), so a renewal whose answer is lost asks the person to sign in again. Disconnecting calls Zendesk's own revoke, `DELETE https://<site>/api/v2/oauth/tokens/current`, and removes the guard's copy whatever Zendesk answers.

## Webhooks

The package names the guard's `hmac-sha256` scheme with the secret `ZENDESK_WEBHOOK_SECRET`: base64 HMAC-SHA256 over the `X-Zendesk-Webhook-Signature-Timestamp` value followed by the raw body, sent in `X-Zendesk-Webhook-Signature`. A delivery's id is read from `X-Zendesk-Webhook-Invocation-Id`.

## Events

The package declares the events Zendesk sends, so an agent subscribes to one by name and gets one run per event:

```ts
entry.webhook('zendesk', Triage).signedWith('zendesk').on('ticket.created')
```

| Event                   | What happened                    |
| ----------------------- | -------------------------------- |
| `ticket.created`        | A ticket was created.            |
| `ticket.status_changed` | The status of a ticket changed.  |
| `ticket.comment_added`  | A comment was added to a ticket. |

The type is read from `type` with its `zen:event-type:` prefix taken off, the event's own id from `id` and when it happened from `time`. Each event starts a run with `{ event, occurredAt }`, and a resent event starts none. The fake exports a sample of each event under `events`. Creating the webhook in Zendesk Admin Center and subscribing it to these events is a manual step.

## Vendor facts

Checked on Zendesk's own pages on 15 November 2026.

- API tokens are deprecated: from 28 July 2026 new accounts cannot create or use them, from 27 October 2026 no new token can be made, and on 30 April 2027 every remaining token is deactivated. Email and password access ended on 12 January 2026, and the implicit and password grants stopped on 17 February 2025. Source: [API changelog](https://developer.zendesk.com/api-reference/changelog/changelog/), [Security and authentication](https://developer.zendesk.com/api-reference/introduction/security-and-auth/). So this package has no API token path.
- OAuth: authorize at `https://<site>/oauth/authorizations/new`, token at `https://<site>/oauth/tokens`, which needs the scope on the token request; scopes `read`, `write`, `tickets:read`, `tickets:write`, `users:read`; refreshing rotates both tokens. Source: [Using OAuth authentication](https://support.zendesk.com/hc/en-us/articles/4408845965210), [Grant type tokens](https://developer.zendesk.com/api-reference/ticketing/oauth/grant_type_tokens/).
- Revoke: `DELETE /api/v2/oauth/tokens/current` revokes the token the call carries. Source: [OAuth tokens](https://developer.zendesk.com/api-reference/ticketing/oauth/oauth_tokens/).
- Tickets, comments and search: [Tickets](https://developer.zendesk.com/api-reference/ticketing/tickets/tickets/), [Ticket comments](https://developer.zendesk.com/api-reference/ticketing/tickets/ticket_comments/) (agents only, 100 a page, cursor, oldest first), [Search](https://developer.zendesk.com/api-reference/ticketing/ticket-management/search/) (100 a page, at most 1000 results).
- Rate limits: 429 with Retry-After; a ticket takes at most 30 updates in 10 minutes per user. Source: [Rate limits](https://developer.zendesk.com/api-reference/introduction/rate-limits/).
- Webhook signing: [Verifying webhook authenticity](https://developer.zendesk.com/documentation/webhooks/verifying/).

## Check it

Run `npm test`. It runs the Baori connector suite on this folder and the package's own tests.

More: [the Zendesk page of the Connectors module](../../docs/modules/connectors/features/zendesk/technical.md).

## Registering the webhook

The guard does not register this webhook. Create a Zendesk webhook with this endpoint URL, POST and JSON, subscribed to the events below. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
