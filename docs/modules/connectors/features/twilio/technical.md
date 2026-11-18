# Twilio: research and path

Research step R-twilio, done before any code. Every fact below was read on Twilio's own pages on 17 November 2026. A fact not found there is written as not found.

## Path

The HTTP executor on the REST API 2010-04-01. Twilio's hosted MCP server at `https://mcp.twilio.com/docs` is a Public Beta that searches API specs and docs and "does not execute API calls". `@twilio-alpha/mcp` is a Twilio Alpha server each user runs locally with `npx`, over every public Twilio API. Neither is a stable hosted server a key reaches with tools this narrow, so the package names the three Message calls it needs.

## Vendor facts

| Fact                                                                                                                                                                                                                                                                                       | Source                                                                                                                                                                                         |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The hosted MCP server is Public Beta, read-only, two tools (`twilio__search`, `twilio__retrieve`), no auth, and does not execute API calls                                                                                                                                                 | [Twilio MCP server](https://www.twilio.com/docs/ai/mcp)                                                                                                                                        |
| `@twilio-alpha/mcp` is a Twilio Alpha MCP server run with `npx`, exposing all of Twilio's public API, filtered by `--services` and `--tags`                                                                                                                                                | [twilio-labs/mcp](https://github.com/twilio-labs/mcp)                                                                                                                                          |
| HTTP basic auth: API key SID and secret, or Account SID and auth token                                                                                                                                                                                                                     | [requests to Twilio](https://www.twilio.com/docs/usage/requests-to-twilio)                                                                                                                     |
| Key types Main, Standard and Restricted; a Restricted key has chosen permissions, at most 100                                                                                                                                                                                              | [API keys](https://www.twilio.com/docs/iam/api-keys), [Restricted API keys](https://www.twilio.com/docs/iam/api-keys/restricted-api-keys)                                                      |
| `POST`, `GET` and list on `/2010-04-01/Accounts/{AccountSid}/Messages.json`; `AccountSid` is `^AC[0-9a-fA-F]{32}$`; a list takes `To`, `From`, `DateSent`, `PageSize` (1 to 1000) and is newest first; no idempotency key is documented                                                    | [Message resource](https://www.twilio.com/docs/messaging/api/message-resource)                                                                                                                 |
| 429 with error 20429 when an account exceeds its REST concurrency; not processed and safe to retry after backing off                                                                                                                                                                       | [20429](https://www.twilio.com/docs/api/errors/20429)                                                                                                                                          |
| `X-Twilio-Signature`: base64 HMAC-SHA1 keyed with the auth token over the full URL with scheme, port and query, then each POST parameter name and value sorted by name, no delimiter; example token `12345` gives `L/OH5YylLD5NRKLltdqwSvS0BnU=`; a JSON body adds `bodySHA256` to the URL | [webhook security](https://www.twilio.com/docs/usage/security), [secure webhooks](https://www.twilio.com/docs/usage/webhooks/webhooks-security)                                                |
| `I-Twilio-Idempotency-Token` distinguishes retry attempts; one retry by default, on connect failure                                                                                                                                                                                        | [connection overrides](https://www.twilio.com/docs/usage/webhooks/webhooks-connection-overrides)                                                                                               |
| Incoming messages post `MessageSid`, `AccountSid`, `From`, `To`, `Body`, `NumMedia` form-encoded; status callbacks add `MessageStatus` and `ErrorCode`, for every status change after creation                                                                                             | [incoming request](https://www.twilio.com/docs/messaging/guides/webhook-request), [status callbacks](https://www.twilio.com/docs/messaging/guides/outbound-message-status-in-status-callbacks) |

## Choices

- **A new `twilio` signing scheme.** No existing scheme signs the address followed by the sorted form fields. Modeled on `hubspot-v3`, it signs the guard's public address (`--console`) and never the request's Host. HMAC-SHA1 is the only algorithm Twilio offers. It is tested against Twilio's documented example.
- **The delivery id is the token header, not `MessageSid`.** Each status of one message carries the same `MessageSid`, and an event id repeated with another type is refused, so the second status would be lost.
- **Two events by one field.** An event type may now be named by whether a field is present: `MessageStatus` present is `message.status`, absent is `message.received`.
- **The account is a connection setting.** The package names `accountField: 'AccountSid'`, and the build fixes that input of every tool to the connection's `account`, which also checks a webhook's `AccountSid`.
- **The SMS is never retried.** Twilio documents no idempotency key, so `send-sms` declares `accepted: false`.
- **No Lookup.** Lookup v2 is on `lookups.twilio.com` and its paid data packages reach past these scopes.

## Unconfirmed

- Whether `I-Twilio-Idempotency-Token` is on every messaging webhook.
- The exact Restricted key Messaging permission names, published only as a PDF.
- Whether a 429 carries `Retry-After`.

## Webhook registration

Read on 17 November 2026 on [https://www.twilio.com/docs/phone-numbers/api/incomingphonenumber-resource](https://www.twilio.com/docs/phone-numbers/api/incomingphonenumber-resource). The IncomingPhoneNumber resource takes smsUrl and smsMethod (POST) on update, with the account's credentials. The address is set per phone number, not as a registration that lists events, so it does not fit the registration here; registering through it is filed as follow-up.

The guard does not register it; `baori doctor --console <address>` and `baori connect` print the exact address and events to paste. Set this URL as the phone number's smsUrl, with smsMethod POST.
