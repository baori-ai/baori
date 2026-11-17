# Perspective: research and path

Research step R-perspective, done before any code. Every fact below was read on Perspective's own pages on 16 November 2026. A fact not found there is written as not found.

## Path

The HTTP executor on Perspective's API v1, by ruling D-01M7JMVAG47AD1MP2V0M2Q5NK0. The MCP server takes an OAuth2 Bearer token checked against Auth0 only, so the guard cannot hold its sign-in; the REST API takes an API key. There is one read tool, `get-contact`. Perspective's lead notices are not signed, so they stay as hints: the guard passes only the contact id to the run, and the agent fetches the contact with `get-contact`.

## Vendor facts

| Fact                                                                                                                                                                                            | Source                                                                                                                                                                                                                               |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| REST API at `https://api.perspective.co/v1`, key in the `x-perspective-api-key` header; only Admins create keys                                                                                 | [API overview](https://developers.perspective.co/api-reference/overview), [API keys](https://developers.perspective.co/getting-started/api-keys), [Authentication](https://developers.perspective.co/getting-started/authentication) |
| `GET https://api.perspective.co/v1/funnels/{funnelId}/contacts/{contactId}` reads one contact, with the `x-perspective-api-key` header, and answers `{ data: Contact }`                         | [Get Contact](https://developers.perspective.co/api-reference/contacts/get-contact)                                                                                                                                                  |
| Reads need the `crm:read` permission; writes need `crm:write`                                                                                                                                   | [Get Contact](https://developers.perspective.co/api-reference/contacts/get-contact), [Contacts and CRM](https://developers.perspective.co/guides/contacts-crm)                                                                       |
| Get Contact answers 400 for a missing or invalid id, 401 for a missing or invalid key, 403 for a key without `crm:read`, 404 for no such contact in the funnel, and 500                         | [Get Contact](https://developers.perspective.co/api-reference/contacts/get-contact)                                                                                                                                                  |
| Every error has the shape `{ error, status }`                                                                                                                                                   | [Errors](https://developers.perspective.co/getting-started/errors)                                                                                                                                                                   |
| The rate limit is 100 requests a minute; a 429 carries `RateLimit-Limit`, `RateLimit-Remaining` and `RateLimit-Reset` (seconds), and `retryAfter` (seconds) in its JSON body                    | [Errors](https://developers.perspective.co/getting-started/errors)                                                                                                                                                                   |
| A New Lead notice carries `contactId`, the id Get Contact takes, and `id`, the visitor's funnel session; `contactId` is null when the contact was not ready in the CRM when the notice was sent | [Get Contact](https://developers.perspective.co/api-reference/contacts/get-contact)                                                                                                                                                  |
| The help article calls `id` the contact id. It disagrees with the API reference; the package follows the reference and reads `contactId`                                                        | [How do I use webhooks for my funnel](https://intercom.help/perspective-funnels/en/articles/5199389-how-do-i-use-webhooks-for-my-funnel)                                                                                             |
| The notice body carries `funnelName` and `meta`, and no funnel id                                                                                                                               | [How do I use webhooks for my funnel](https://intercom.help/perspective-funnels/en/articles/5199389-how-do-i-use-webhooks-for-my-funnel)                                                                                             |
| Webhook triggers: New Lead and Funnel completed, a POST to the address set on the funnel, up to 3 webhooks per trigger                                                                          | [How do I use webhooks for my funnel](https://intercom.help/perspective-funnels/en/articles/5199389-how-do-i-use-webhooks-for-my-funnel)                                                                                             |
| MCP server at `POST https://api.perspective.co/mcp`, with an OAuth2 Bearer token checked against Auth0                                                                                          | [Connecting](https://developers.perspective.co/mcp/connecting), [MCP authentication](https://developers.perspective.co/mcp/authentication)                                                                                           |

## Unconfirmed

Not found on Perspective's pages. Each is held as not found and never guessed.

1. Whether a Funnel completed notice carries `contactId`. A notice without one is refused.
2. Whether Perspective retries a notice that was not accepted.
3. Whether a notice carries a delivery id of its own. The guard dedupes on `contactId` instead.
4. Whether a notice is signed, or a shared secret is offered. None is named, so the guard trusts nothing in a notice.

## What was built

- Perspective names no `state`, so the guard does not read the contact before it claims a repeat record and keys a notice on `contactId` alone: `get-contact` needs the funnel id, which a notice does not carry. A forged notice for a known `contactId` starts a run that reads the real contact, and the genuine notice is then a replay.
- The guard's `hint` webhook scheme. A package names `signing: 'hint'`, the read tool that fetches what a notice names in `fetch`, and the id field in `deliveryId.field`; it names no secret. The door skips the signature but keeps the rate limit, reads only `contactId`, refuses a notice whose `contactId` is missing or null with the no-delivery-id answer, starts the run with exactly `{ "contactId": "<id>" }`, and starts one run per contact id per route. There are no `.on` events, since the body names no event type. The suite checks that `fetch` names a read tool of the package.
- The funnel id comes from the project: `get-contact` takes `funnelId` as input, the way the GoHighLevel tools take a location id.
- One tool on the HTTP executor with the key in `x-perspective-api-key`. A 429 waits the seconds of `RateLimit-Reset`, or of `retryAfter` in its body, and is not retried in a loop.
- Proofs: the conformance suite, the live path against the fixture server in `runtime/internal/connector/perspective_live_test.go`, the door in `runtime/internal/door/perspective_test.go`, a built shop in `test/connector-perspective-acceptance.test.ts`, and the opt-in smoke `test/connector-perspective-smoke.test.ts` (`PERSPECTIVE_SMOKE_TOKEN`, `PERSPECTIVE_SMOKE_FUNNEL`), registered only when both are set.

## Webhook registration

Read on 17 November 2026 on [https://intercom.help/perspective-funnels/en/articles/5199389-how-do-i-use-webhooks-for-my-funnel](https://intercom.help/perspective-funnels/en/articles/5199389-how-do-i-use-webhooks-for-my-funnel). The help article says Perspective forwards each new response to the webhook URL set in the funnel's webhook integration, with triggers such as New Lead. No registration API was found.

The guard does not register it; `baori doctor --console <address>` and `baori connect` print the exact address and events to paste. In the funnel's Webhooks integration, set this URL for the New Lead trigger.
