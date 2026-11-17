# HubSpot CRM: how it works

- **The package.** `packages/connector-hubspot` is data only: the `baori` block declares driver `hubspot`, env `HUBSPOT_CLIENT_ID` and `HUBSPOT_CLIENT_SECRET`, the host `api.hubapi.com`, a person sign-in, the nine tools and the webhook scheme `hubspot-v3` with the event field `portalId` as its account; `openapi.json` describes the operations under dated `2026-09` paths; `fake.js` answers every tool.
- **Sign-in.** Authorization code with state and an S256 PKCE challenge, authorize at `https://app.hubspot.com/oauth/authorize`, token at `https://api.hubapi.com/oauth/2026-09/token`, scopes `oauth`, `crm.objects.contacts.read`, `crm.objects.contacts.write`, `crm.objects.deals.read` and `crm.objects.deals.write`. The token is renewed on its `expires_in` before a call, never on a 401, and no scope is sent on a renewal. Withdrawing posts the refresh token once to `https://api.hubapi.com/oauth/2026-03/token/revoke` in a form and drops the row whatever HubSpot answers. No OAuth v1 address and no numbered `/crm/v3/` path is used.
- **Searches.** Each search fixes its property and operator; an input gives only the value, a limit (10 by default, at most 200, refused above before any request) and the cursor. Ids are numeric before they enter a path.
- **Writes.** Every write waits for its bound approval and declares that HubSpot takes no idempotency key, so a lost answer is unknown and never sent again. `create-note` fills its association (type 202 to a contact by default, 214 to a deal, category `HUBSPOT_DEFINED`) from the schema default before the approval binds it, so the bound input is the sent input. A note HubSpot refuses ends the run with HubSpot's reason and no retry. A 429 with no Retry-After that carries `X-HubSpot-RateLimit-Interval-Milliseconds` or the error type `RATE_LIMIT` is not retried; the error says to try again in the wait HubSpot names in that header, or one second. Any other 429, for HubSpot or another connector, is retried a bounded number of times as before.
- **The signed address.** `X-HubSpot-Signature-v3` is the base64 HMAC-SHA256, keyed with the client secret, of the method, the address, the raw body and the millisecond `X-HubSpot-Request-Timestamp`, inside 5 minutes either way. The address is the guard's configured public address (`--console`) followed by the request URI, with HubSpot's twelve listed escapes decoded. A delivery's Host and X-Forwarded headers never feed it, so a forged host cannot make a signature match. With no public address set, the guard uses its own listening address, its host as given and the port it actually got, and a delivery through a proxy fails verification: set `--console` to the address HubSpot posts to. A live guard with a `hubspot-v3` route and no `--console` logs one warning at start naming the routes.
- **Events.** A delivery is an array of events. Each event's `portalId` must equal the connection's `account`, else nothing starts; an empty array is refused. The unique event ids, joined, are the delivery id, so a redelivery starts no second run, and the run gets `{ events }` and follows the first event.
- **Proofs.** `packages/connector-hubspot/test`, `packages/baori/test/hubspot-tools.test.ts`, the Go tests `runtime/internal/connector/hubspot_*_test.go`, `runtime/internal/signing/hubspot_test.go`, `runtime/internal/door/hubspot_test.go` and `runtime/internal/engine/hubspot_write_test.go`, and `test/lead-follow-up-play.test.ts`, gathered by `test/lead-follow-up-acceptance.test.ts`. The opt-in live smoke is `test/connector-hubspot-smoke.test.ts`.

## Vendor facts

Checked on HubSpot's own pages on 15 November 2026.

| Fact                                                                        | Source                                                                                                                            |
| --------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| OAuth v1 addresses give errors from 16 February 2027                        | [v1 OAuth deprecation](https://developers.hubspot.com/changelog/v1-oauth-api-deprecation)                                         |
| Numbered CRM paths go unsupported; the latest dated label is 2026-09        | [Migration guide](https://developers.hubspot.com/docs/api-reference/legacy/migration-guide)                                       |
| Tokens last 1800 seconds; refresh and revoke addresses                      | [Manage OAuth tokens](https://developers.hubspot.com/docs/api-reference/latest/authentication/manage-oauth-tokens.md)             |
| The contacts and deals scopes; no notes scope is listed                     | [Scopes](https://developers.hubspot.com/docs/apps/developer-platform/build-apps/authentication/scopes.md)                         |
| Search takes at most 200 a page and 5 requests a second                     | [Search the CRM](https://developers.hubspot.com/docs/api-reference/latest/crm/search-the-crm.md)                                  |
| Notes and their association types 202 and 214                               | [Notes](https://developers.hubspot.com/docs/api/crm/notes)                                                                        |
| Rate limits and the rate limit headers                                      | [Usage details](https://developers.hubspot.com/docs/api/usage-details)                                                            |
| The v3 signature over method, address, body and timestamp, within 5 minutes | [Request validation](https://developers.hubspot.com/docs/apps/developer-platform/build-apps/authentication/request-validation.md) |

## Open points

Each is package data, and `test/connector-hubspot-smoke.test.ts` reports what HubSpot answers on the owner's test account. With the four `HUBSPOT_SMOKE_` keys set it renews and reads only; it writes a note, which settles the second point, only with `HUBSPOT_SMOKE_WRITE=1` as well, and it never revokes the sign-in, which the revoke test on the fixture server proves (AC-8).

1. The token path family, 2026-09 or 2026-03.
2. The notes path `POST /crm/objects/2026-09/notes` is inferred from the contacts and deals pattern, and notes are reached through the contacts and deals scopes; if they need a further scope, that is a new owner decision.
3. Whether the refresh token rotates. It is treated as not rotating, and a refresh token a renewal returns is stored over the old one.

## Webhook registration

Read on 17 November 2026 on [https://developers.hubspot.com/docs/api-reference/webhooks-webhooks-v3/guide](https://developers.hubspot.com/docs/api-reference/webhooks-webhooks-v3/guide). The Webhooks v3 guide was read; that a connection's OAuth access token may create the app's subscriptions was not stated on the part read, so it is unconfirmed. This connection signs in as a person.

The guard does not register it; `baori doctor --console <address>` and `baori connect` print the exact address and events to paste. Set this target URL in the HubSpot app's webhook settings and subscribe to the events below.
