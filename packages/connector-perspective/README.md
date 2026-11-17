# @baori/connector-perspective

The Perspective connector for Baori. It is data: the `baori` block of package.json declares the host, the key, the scope, the unsigned lead notices and its one tool; openapi.json describes the operation; fake.js answers the tool on fakes, so Play needs no key and no account. It holds no call code and never reads a key.

## Path

The HTTP executor on Perspective's API v1 (ruling D-01M7JMVAG47AD1MP2V0M2Q5NK0). The package calls `https://api.perspective.co` with an API key in the `x-perspective-api-key` header, and the key needs the `crm:read` permission only.

## Install

It is a workspace of this repository and private for now. A project lists it in its `dependencies`, and installing at the root links it:

```sh
npm install
```

Then name a connection of driver `perspective`, with the key read from the environment:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  perspective: { driver: 'perspective', key: env('PERSPECTIVE_TOKEN') },
})
```

Make the API key in Perspective with the `crm:read` permission and nothing more.

## Tools

| Tool          | Access | Scope      | What it does                                                             |
| ------------- | ------ | ---------- | ------------------------------------------------------------------------ |
| `get-contact` | read   | `crm:read` | Reads one contact of one funnel by the funnel's id and the contact's id. |

Contacts belong to a funnel, so the tool takes `funnelId` as well as `contactId`. A lead notice does not carry the funnel's id, so the project gives it: the agent's step passes the funnel id it was written for, the way the GoHighLevel tools take a location id as input. Ids are plain words before they enter a path. There is no write.

Every answer is Perspective's or the visitor's own text and is untrusted: a funnel answer or a name that holds instructions can neither add a tool nor start a write.

## Rate limits

100 requests a minute. A 429 answers `{ "error": "Rate limit exceeded", "status": 429, "retryAfter": 60 }` with `RateLimit-Limit`, `RateLimit-Remaining` and `RateLimit-Reset` headers, so the guard waits the seconds of `RateLimit-Reset`, or of `retryAfter`, and does not retry in a loop.

## Webhooks

Perspective signs nothing it sends, so the package names the guard's `hint` scheme. A notice is a hint, never data: the guard skips the signature check, still counts the sender against its rate limit, reads only `contactId` from the body, and starts the run with exactly `{ "contactId": "<id>" }`. No other field of the notice reaches a step. The agent then fetches the contact with `get-contact`. A notice with no `contactId`, or a null one, is refused, and a repeat for the same contact starts one run. There are no `.on` events, since a notice carries no event type.

```ts
entry.webhook('perspective-leads', FollowUp).signedWith('perspective')
```

The fake exports a sample New Lead notice as `notice`. Adding the webhook in the funnel's settings is a manual step.

## Vendor facts

Read on Perspective's own pages on 16 November 2026.

- `GET https://api.perspective.co/v1/funnels/{funnelId}/contacts/{contactId}` with the `x-perspective-api-key` header, the `crm:read` permission, and the answer `{ data: Contact }`: [Get Contact](https://developers.perspective.co/api-reference/contacts/get-contact).
- Errors 400, 401, 403, 404 and 500 in the shape `{ error, status }`, the limit of 100 a minute, the `RateLimit-*` headers and `retryAfter` in a 429 body: [Errors](https://developers.perspective.co/getting-started/errors).
- The New Lead and Funnel completed triggers, and the notice body with `funnelName`: [How do I use webhooks for my funnel](https://intercom.help/perspective-funnels/en/articles/5199389-how-do-i-use-webhooks-for-my-funnel).

The Get Contact page says a New Lead notice carries `contactId`, which may be null when the contact is not ready, and that its `id` names the funnel session. The help article calls `id` the contact. The package follows the API reference and reads `contactId`.

Unconfirmed, held as found and never guessed:

1. Whether a Funnel completed notice carries `contactId`.
2. Whether Perspective retries a notice that was not accepted.
3. Whether a notice carries a delivery id of its own.
4. Whether a notice is signed. None of Perspective's pages names a signature.

Run `test/connector-perspective-smoke.test.ts` from the repository with `PERSPECTIVE_SMOKE_TOKEN` and `PERSPECTIVE_SMOKE_FUNNEL` set. It reads only. It is not registered unless both are set.

## Check it

Run `npm test`. It runs the Baori connector suite on this folder and the package's own tests.

More: [the Perspective page of the Connectors module](../../docs/modules/connectors/features/perspective/technical.md).

## Registering the webhook

The guard does not register this webhook. In the funnel's Webhooks integration, set this URL for the New Lead trigger. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
