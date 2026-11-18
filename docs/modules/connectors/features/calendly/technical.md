# Calendly: research and path

Research step R-calendly, done before any code. Every fact below was read on Calendly's own developer pages on 17 November 2026. A fact not found there is written as not found.

## Path

The HTTP executor on the API v2. Calendly hosts an MCP server at `https://mcp.calendly.com`, but it takes only OAuth 2.1 with PKCE and dynamic client registration through a browser consent screen, and its page lists personal access tokens among the bearer tokens it does not support. A guard on a personal access token cannot reach it, so the package names the six calls it needs on the API the MCP tools map to.

## Vendor facts

| Fact                                                                                                                                                                                                                                                                                                    | Source                                                                                                                                             |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| The MCP server is hosted at `https://mcp.calendly.com`; OAuth 2.1 with PKCE and DCR only; "Non-OAuth bearer tokens (e.g. personal access tokens)" are not supported; its scopes are `mcp:scheduling:read` and `mcp:scheduling:write`                                                                    | [Calendly MCP server](https://developer.calendly.com/docs/mcp/calendly-mcp-server)                                                                 |
| A personal access token is made with at least one chosen scope, shown once; up to 10 per user; an organization admin's token reaches everyone in the organization                                                                                                                                       | [personal access tokens](https://developer.calendly.com/docs/authentication/how-to-authenticate-with-personal-access-tokens)                       |
| Scopes per endpoint: `users:read` for `GET /users/me`; `scheduled_events:read` for the event and invitee reads; `scheduled_events:write` for the cancellation; `scheduling_links:write` for `POST /scheduling_links`; a `:write` scope includes its `:read`; tokens from before scopes keep full access | [scopes](https://developer.calendly.com/docs/authentication/scopes)                                                                                |
| `POST /scheduled_events/{uuid}/cancellation` takes an optional `reason` and answers 201 with the cancellation; a repeat is 403 `Permission Denied` with `Event is already canceled`, a past event `Event in the past`                                                                                   | [Cancel Event](https://developer.calendly.com/api-docs/calendly-api/scheduled-events/create-scheduled-event-cancellation)                          |
| `GET /scheduled_events` takes `user`, `organization`, `group`, `invitee_email`, `status`, `sort`, `min_start_time`, `max_start_time` (UTC), `page_token` and `count` (1 to 100); `POST /scheduling_links` takes `max_event_count` (`"1"`), `owner` (an event type uri) and `owner_type` (`EventType`)   | [OpenAPI](https://developer.calendly.com/openapi/calendly-api.yaml)                                                                                |
| 500 requests per user a minute on paid plans, 50 on the free plan; 429 with `X-RateLimit-Limit`, `X-RateLimit-Remaining` and `X-RateLimit-Reset`, the seconds to the reset                                                                                                                              | [rate limits](https://developer.calendly.com/api-docs/overview/rate-limits)                                                                        |
| `Calendly-Webhook-Signature: t=<unix>,v1=<hex>`, the HMAC-SHA256 of `<t>.<raw body>` with the signing key; a personal access token's subscription signs only when a key is set at creation; the sample rejects a timestamp over 3 minutes old                                                           | [webhook signatures](https://developer.calendly.com/api-docs/overview/webhooks/webhook-signatures)                                                 |
| The payload holds `event`, `created_at` (to the microsecond), `created_by` and `payload`, the invitee                                                                                                                                                                                                   | [OpenAPI](https://developer.calendly.com/openapi/calendly-api.yaml)                                                                                |
| `invitee.created` and `invitee.canceled`; the same invitee uri appears in both, to match a cancel to its booking                                                                                                                                                                                        | [webhook subscriptions](https://developer.calendly.com/docs/api-guides/receive-data-from-scheduled-events-in-real-time-with-webhook-subscriptions) |
| A failed delivery is retried for 24 hours with exponential back-off, then the webhook is disabled                                                                                                                                                                                                       | [webhook errors](https://developer.calendly.com/api-docs/overview/webhooks/webhook-errors)                                                         |
| A delivery id header                                                                                                                                                                                                                                                                                    | not found                                                                                                                                          |

## Choices

- **Bearer sign-in.** `signIn: { kind: 'key' }`, one host, `api.calendly.com`.
- **Calendly's own scopes.** Tokens now carry scopes, so the package names the four its tools need, one each, rather than a read and write pair as Twilio and WooCommerce do for vendors with none.
- **Six tools, six calls.** Each has its own operation and only its own fields, and a test proves each refuses another's before a request. A user, organization or event type uri must name `api.calendly.com` and its own kind of resource.
- **The cancel reason required.** Calendly takes it as optional; the package requires it, so every cancel states why.
- **Never retried.** Neither write takes an idempotency key, so both declare `accepted: false`. A cancel is idempotent by nature: a repeat is refused, never a second cancel.
- **The single-use link kept.** It fits cleanly: one event type uri, one fixed count, its own scope, and it books nothing.
- **The stripe scheme reused.** Calendly's signature is Stripe's form in another header. The stripe scheme now reads `signatureHeader` when a package names one, `Stripe-Signature` otherwise; the hmac-sha256 options do not cover it, as they read the timestamp from its own header and sign `<timestamp><body>` with no dot. No scheme was added.
- **The delivery id.** `created_at` joined with `event`, by the Meta precedent of joining an id with its status. The invitee `payload.uri` is nested, which a delivery id field cannot name, and it is the same in a booking and its cancel. The guard keeps ids 3 days, past Calendly's 24 hours of retries.

## Unconfirmed

- Whether a retried delivery carries the same `created_at`.
- Whether a 429 carries `Retry-After`.
- Whether the cancel reason is shown to invitees.

## Webhook registration

Read on 17 November 2026 on [https://developer.calendly.com/api-docs/c1ddc06ce1f1b-create-webhook-subscription](https://developer.calendly.com/api-docs/c1ddc06ce1f1b-create-webhook-subscription). The page is rendered by script and its text could not be read, so whether a personal access token may create a webhook subscription is unconfirmed. Nothing is registered by the guard until it is read.

The guard does not register it; `baori doctor --console <address>` and `baori connect` print the exact address and events to paste. Create a webhook subscription with this URL and the events below, with a signing key you also set as the connection's signing secret.
