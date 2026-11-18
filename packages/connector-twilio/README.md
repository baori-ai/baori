# @baori/connector-twilio

The Twilio connector for Baori. It is data: the `baori` block of package.json declares the host, the API key, the read and write reach, the signed messaging webhooks and its three tools; openapi.json describes the three REST API 2010-04-01 Message calls; fake.js answers every tool on fakes, so Play needs no key. It holds no call code and never reads a key.

Vendor facts were read on Twilio's own pages on 17 November 2026.

## Path

The HTTP executor on the REST API at `https://api.twilio.com/2010-04-01/Accounts/{AccountSid}/...`, with an API key SID and secret, or the Account SID and auth token, as HTTP basic auth, and form-encoded bodies ([requests to Twilio](https://www.twilio.com/docs/usage/requests-to-twilio)).

Twilio has two MCP servers, and neither fits:

- The hosted server at `https://mcp.twilio.com/docs` is a Public Beta that only searches Twilio's API specs and docs. Twilio says it is read-only and "does not execute API calls on your behalf" ([Twilio MCP server](https://www.twilio.com/docs/ai/mcp)).
- `@twilio-alpha/mcp` is a Twilio Alpha server run locally with `npx`, exposing every public Twilio API ([twilio-labs/mcp](https://github.com/twilio-labs/mcp)). It is an alpha that runs on the user's machine, not a hosted vendor server, and its tools reach far wider than these scopes.

So the package takes the REST API, whose few calls it can name.

## Install

It is a workspace of this repository and private for now. A project lists it in its `dependencies`, and installing at the root links it:

```sh
npm install
```

Then name a connection of driver `twilio`:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  twilio: {
    driver: 'twilio',
    key: env('TWILIO_API_KEY_SID'),
    secret: env('TWILIO_API_KEY_SECRET'),
    account: 'AC0123456789abcdef0123456789abcdef',
  },
})
```

The `account` setting is the Account SID. Every Twilio path names it, and the build fixes the `AccountSid` input of every tool to it, so no call reaches another account. The same setting refuses a webhook whose `AccountSid` names another account.

## Scopes

Twilio has no OAuth scopes. It has three key types ([API keys](https://www.twilio.com/docs/iam/api-keys)): Main (full access, like the auth token), Standard (everything but accounts and keys), and Restricted (only the permissions chosen) ([Restricted API keys](https://www.twilio.com/docs/iam/api-keys/restricted-api-keys)). The package names its reach as `read` and `write`, as the WooCommerce package names its key permissions. For the narrowest reach, make a Restricted key with only the Messaging permissions to read messages and create them.

## Tools

| Tool            | Access | Scope   | What it does                                                                       |
| --------------- | ------ | ------- | ---------------------------------------------------------------------------------- |
| `send-sms`      | write  | `write` | Sends one SMS from a number of the account to one person.                          |
| `get-message`   | read   | `read`  | Reads one message by its SID: its text, numbers, status and error.                 |
| `list-messages` | read   | `read`  | Lists messages, most recently sent first, fifty a page at most, by number and day. |

Every SID is its prefix and 32 hex digits (`AC`, `SM`, `MM`), and every number is E.164, so no path can be widened.

## Sending

`send-sms` sends a message to a person, so it is a write that is never retried. Twilio's Message resource takes no idempotency key ([Message resource](https://www.twilio.com/docs/messaging/api/message-resource)), so the tool declares `idempotency: { accepted: false }`: a send whose answer is lost parks with its outcome unknown, and is never sent again, as a money write without a key is guarded.

The send takes only `To`, `From` and `Body`. It never takes `StatusCallback` or `MediaUrl`, which would make Twilio call or fetch an address the agent chose, or `MessagingServiceSid`.

There is no Lookup tool. Lookup v2 is on another host, `lookups.twilio.com`, and its paid data packages reach beyond these two scopes, so it is left out.

## Rate limits

Twilio limits the concurrent REST requests of an account. Over it, it answers `429 Too Many Requests` with error 20429, a request that was not processed and is safe to retry after backing off ([20429](https://www.twilio.com/docs/api/errors/20429)). The guard waits as `Retry-After` says when it is sent and retries a read a bounded number of times; a send is never retried. Twilio queues messages past an account's sending rate rather than refusing them.

## Webhooks

Twilio signs every webhook with `X-Twilio-Signature`: the base64 HMAC-SHA1, keyed with the auth token, of the full address it called, with the scheme, port and query, followed by every POST form parameter's name and value, sorted by name with no delimiter ([webhook security](https://www.twilio.com/docs/usage/security)). HMAC-SHA1 is the only algorithm Twilio offers. No other guard scheme signs the address and sorted form fields, so the guard has a `twilio` scheme, checked against Twilio's documented example (auth token `12345`, `L/OH5YylLD5NRKLltdqwSvS0BnU=`). A JSON delivery names the SHA-256 of its body in the address's `bodySHA256` parameter, and the scheme checks that too.

The guard signs over its own public address, so start it with `--console` set to the address Twilio calls, as for HubSpot. Twilio signs no timestamp, so a repeat is refused by its delivery id, `I-Twilio-Idempotency-Token`, which Twilio says distinguishes retry attempts ([connection overrides](https://www.twilio.com/docs/usage/webhooks/webhooks-connection-overrides)). `MessageSid` is not the id: each status of one message carries the same `MessageSid`, so the second status would be dropped.

Two events are declared ([messaging webhooks](https://www.twilio.com/docs/usage/webhooks/messaging-webhooks)):

- `message.received`: a person sent a message to a number of the account. It carries no `MessageStatus`.
- `message.status`: a message the account sent changed status, named in `MessageStatus` ([status callbacks](https://www.twilio.com/docs/messaging/guides/outbound-message-status-in-status-callbacks)).

```ts
entry.webhook('twilio-texts', Texts).signedWith('twilio').on('message.received')
```

## Untrusted text

Every message body is the sender's own text and is untrusted: a body that holds instructions can neither add a tool nor start a write.

## Unconfirmed

- Whether Twilio sends `I-Twilio-Idempotency-Token` on every messaging webhook; it is documented only on the connection overrides page. A delivery without it is refused.
- The exact names of the Restricted key Messaging permissions, which Twilio publishes only as a PDF.
- Whether Twilio sends `Retry-After` with a 429; its error page says only to back off.

## Check it

```sh
npm test --workspace packages/connector-twilio
```

## Docs

See [Connectors](../../docs/instructions/connectors/README.md) and [Writing a connector](../../docs/instructions/connectors/authoring.md).

## Registering the webhook

The guard does not register this webhook. Set this URL as the phone number's smsUrl, with smsMethod POST. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
