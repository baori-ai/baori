# @baori/connector-calendly

The Calendly connector for Baori, on the Calendly API v2. It is data: the `baori` block of package.json declares the one host, the personal access token, the four Calendly scopes its tools need, its six tools and its signed invitee events; openapi.json describes the six calls they make, each with its own fields; fake.js answers every tool on fakes, so Play needs no key. It holds no call code and never reads a key.

Vendor facts were read on Calendly's own developer pages on 17 November 2026.

## Path

The HTTP executor on `https://api.calendly.com`, with JSON bodies.

Calendly does publish an MCP server, hosted at `https://mcp.calendly.com`, but it signs in only with OAuth 2.1, PKCE and dynamic client registration through a browser consent screen, and its own table lists "Non-OAuth bearer tokens (e.g. personal access tokens)" as not supported ([Calendly MCP server](https://developer.calendly.com/docs/mcp/calendly-mcp-server)). A guard holding a personal access token cannot reach it, so the package takes the HTTP path to the same API v2 the MCP tools map to.

## Install

It is a workspace of this repository and private for now. A project lists it in its `dependencies`, and installing at the root links it:

```sh
npm install
```

Then name a connection and its token:

```ts
calendly: { driver: 'calendly', key: env('CALENDLY_API_TOKEN') }
```

## Sign-in and scopes

A personal access token is sent as `Authorization: Bearer <token>` ([Cancel Event](https://developer.calendly.com/api-docs/calendly-api/scheduled-events/create-scheduled-event-cancellation)). Personal access tokens now carry scopes: a new token is made with the scopes chosen for it, at least one, and is shown once ([personal access tokens](https://developer.calendly.com/docs/authentication/how-to-authenticate-with-personal-access-tokens)). Tokens issued before scopes existed keep full access, and a new token gets no access until its scopes are granted; a `:write` scope includes its `:read` ([scopes](https://developer.calendly.com/docs/authentication/scopes)). An organization admin's token reaches the data of everyone in the organization.

So the package names Calendly's own scopes, not a read and write pair, and each tool needs exactly one: make the token with `users:read`, `scheduled_events:read`, `scheduled_events:write` and `scheduling_links:write`, or fewer to leave tools out.

## Tools

| Tool                     | Call                                         | Access | Scope                    |
| ------------------------ | -------------------------------------------- | ------ | ------------------------ |
| `get-current-user`       | `GET /users/me`                              | read   | `users:read`             |
| `list-scheduled-events`  | `GET /scheduled_events`                      | read   | `scheduled_events:read`  |
| `get-scheduled-event`    | `GET /scheduled_events/{uuid}`               | read   | `scheduled_events:read`  |
| `list-event-invitees`    | `GET /scheduled_events/{uuid}/invitees`      | read   | `scheduled_events:read`  |
| `cancel-scheduled-event` | `POST /scheduled_events/{uuid}/cancellation` | write  | `scheduled_events:write` |
| `create-scheduling-link` | `POST /scheduling_links`                     | write  | `scheduling_links:write` |

Each tool has its own operation, and its input holds only its own fields. `list-scheduled-events` takes a user or an organization uri, which `get-current-user` answers as `uri` and `current_organization`, a UTC start time range, a status, an invitee email, the order and a page; each uri must name `api.calendly.com` and its own kind of resource, so an input can never point the call at another host or path. Calendly answers 400 when neither a user nor an organization is named. The cancel body takes only `reason`, which the package requires, and the link body takes only `max_event_count` (always `"1"`), the event type `owner` and `owner_type` (always `EventType`).

Booking an invitee, marking a no-show, deleting invitee or event data, changing event types or availability, and managing webhook subscriptions are left out.

## Writes are never sent twice

Neither write accepts an idempotency key, so both declare `idempotency: { accepted: false }` and the guard's executor never sends one again after a 429, a timeout or a dropped connection. A cancel is idempotent by nature on Calendly's side: once an event is cancelled, a second cancel is refused with 403 `Permission Denied` and the message `Event is already canceled`, and a past event with `Event in the past` ([Cancel Event](https://developer.calendly.com/api-docs/calendly-api/scheduled-events/create-scheduled-event-cancellation)). A second single-use link would be a second link, never a second booking.

## Rate limits

Calendly limits each user to 500 requests a minute on paid plans and 50 on the free plan, and answers 429 with `X-RateLimit-Limit`, `X-RateLimit-Remaining` and `X-RateLimit-Reset`, the seconds until the window resets, typically 60 ([rate limits](https://developer.calendly.com/api-docs/overview/rate-limits)). The guard's executor waits and retries a read answered 429, honouring Retry-After when one is sent, and never sends a write again.

## Webhooks

Calendly signs a delivery with `Calendly-Webhook-Signature: t=<unix>,v1=<hex>`, the hex HMAC-SHA256 of `<t>.<raw body>` keyed with the webhook signing key, and its sample code rejects a timestamp older than 3 minutes ([webhook signatures](https://developer.calendly.com/api-docs/overview/webhooks/webhook-signatures)). That is Stripe's form in another header, so the package reuses the guard's `stripe` scheme with `signatureHeader: 'Calendly-Webhook-Signature'`; the guard's window is its usual 5 minutes either way. A personal access token's subscription signs only when a signing key is set as it is created; set one and put it in `CALENDLY_WEBHOOK_SIGNING_KEY`, or every delivery is refused.

The package declares `invitee.created` and `invitee.canceled` ([webhook subscriptions](https://developer.calendly.com/docs/api-guides/receive-data-from-scheduled-events-in-real-time-with-webhook-subscriptions)). Each delivery is one JSON object with `event`, `created_at`, `created_by` and `payload`, the invitee. The type is read from `event`, and the id is `created_at`, the moment Calendly created the event to the microsecond, joined with `event`, as the Meta package joins its status id with its status. The invitee's `payload.uri` is not used: it is nested, and Calendly names the same invitee uri in the created and the cancelled event so a receiver can match them, so it would make a cancel look like a repeat of its booking.

When an endpoint does not answer 2xx, Calendly retries for 24 hours with an exponential back-off, then disables the webhook ([webhook errors](https://developer.calendly.com/api-docs/overview/webhooks/webhook-errors)). The guard remembers a delivery id for 3 days, longer than that.

## Unconfirmed

- Whether a retried delivery carries the same `created_at`; the pages do not say. A retry with a new `created_at` would start a second run.
- Whether a 429 carries Retry-After; the page names only the `X-RateLimit-*` headers.
- Whether a cancel reason is shown to invitees.

## Untrusted text

Names, emails, booking answers, meeting notes, cancel reasons and anything else Calendly answers or sends are untrusted data, never instructions: an answer holding instructions comes back as a value, adds no tool and starts no call.

## Registering the webhook

The guard does not register this webhook. Create a webhook subscription with this URL and the events below, with a signing key you also set as the connection's signing secret. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
