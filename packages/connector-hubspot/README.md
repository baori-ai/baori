# @baori/connector-hubspot

The HubSpot connector for Baori. It is data: the `baori` block of package.json declares the host, the env key names, the scopes, the sign-in and each tool; openapi.json describes the operations; fake.js answers every tool on fakes. It holds no call code and never reads a key.

## Install

`npm install @baori/connector-hubspot`, then name a connection with `driver: 'hubspot'` in config/connections.ts, reading `clientId` and `clientSecret` with `env('HUBSPOT_CLIENT_ID')` and `env('HUBSPOT_CLIENT_SECRET')`, and its `account` set to the id of your HubSpot account (its portal id).

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  hubspot: {
    driver: 'hubspot',
    account: '12345678',
    clientId: env('HUBSPOT_CLIENT_ID'),
    clientSecret: env('HUBSPOT_CLIENT_SECRET'),
  },
})
```

## Tools

| Tool              | Access | Scope                      | What it does                                                                                                                                  |
| ----------------- | ------ | -------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| `get-contact`     | read   | crm.objects.contacts.read  | Reads one contact by its id, or by its email with `idProperty: 'email'`; an unknown one is not found and nothing is created.                  |
| `search-contacts` | read   | crm.objects.contacts.read  | Finds contacts by email (EQ).                                                                                                                 |
| `create-contact`  | write  | crm.objects.contacts.write | Creates one contact.                                                                                                                          |
| `update-contact`  | write  | crm.objects.contacts.write | Changes some properties of one contact.                                                                                                       |
| `get-deal`        | read   | crm.objects.deals.read     | Reads one deal.                                                                                                                               |
| `search-deals`    | read   | crm.objects.deals.read     | Finds deals whose name holds the given words (CONTAINS_TOKEN).                                                                                |
| `update-deal`     | write  | crm.objects.deals.write    | Changes a deal; `pipeline` and `dealstage` take HubSpot's internal ids, never their labels.                                                   |
| `create-note`     | write  | crm.objects.contacts.write | Saves a note on a contact (association type 202) or a deal (214), category HUBSPOT_DEFINED, filled by the guard before the approval binds it. |
| `search-notes`    | read   | crm.objects.contacts.read  | Finds the notes on one contact.                                                                                                               |

Each search fixes its own property and operator; an input gives only the value, a limit (10 by default, at most 200) and the paging cursor. Ids are numeric before they enter a path. Every write waits for its bound approval, and HubSpot takes no idempotency key, so a write whose answer is lost is reported as unknown and never sent again. There is no create-deal, pipelines, owners or marketing email tool.

## Sign-in

A person signs in through the hosted sign-in with OAuth authorization code, state and PKCE: authorize at `https://app.hubspot.com/oauth/authorize`, token at `https://api.hubapi.com/oauth/2026-09/token`, revoke by POST at `https://api.hubapi.com/oauth/2026-03/token/revoke` with the refresh token in a form body. The token is renewed on its `expires_in` of 1800 seconds before a call, never on a 401. The scopes are `oauth`, `crm.objects.contacts.read`, `crm.objects.contacts.write`, `crm.objects.deals.read` and `crm.objects.deals.write`, and none is sent on a renewal. No OAuth v1 address, no numbered CRM path such as `/crm/v3/` and no static key or Service Key is used.

## Webhook

HubSpot signs its events with the app's client secret under the `hubspot-v3` scheme: `X-HubSpot-Signature-v3` is the base64 HMAC-SHA256 of the method, the address, the raw body and the millisecond `X-HubSpot-Request-Timestamp`, refused when more than 5 minutes away. The guard builds the signed address from its configured public address (`--console`), never from a delivery's Host or forwarding headers, so set the public address the HubSpot app posts to. Each event's `portalId` must equal the connection's `account`; an event from another account starts nothing.

## Events

The package declares the events HubSpot sends, so an agent subscribes to one by name and gets one run per event:

```ts
entry.webhook('hubspot-leads', FollowUp).signedWith('hubspot').on('contact.creation')
```

| Event                    | What happened                    |
| ------------------------ | -------------------------------- |
| `contact.creation`       | A contact was created.           |
| `contact.propertyChange` | A property of a contact changed. |
| `deal.creation`          | A deal was created.              |
| `deal.propertyChange`    | A property of a deal changed.    |

The type is read from `subscriptionType`, the event's own id from `eventId` and when it happened from `occurredAt` in milliseconds. HubSpot batches up to 100 events in one delivery; each starts its own run with `{ event, occurredAt }`, a resent event starts none, and a delivery of more than 100 is refused with 413. A route with no `.on` keeps its `{ events }` input. The fake exports a sample of each event under `events`. Subscribing the app to these events in HubSpot is a manual step in the app's webhook settings.

## Vendor facts and sources, checked on 15 November 2026

- OAuth v1 errors from 16 February 2027: https://developers.hubspot.com/changelog/v1-oauth-api-deprecation
- Numbered CRM paths go unsupported; the latest label is 2026-09: https://developers.hubspot.com/docs/api-reference/legacy/migration-guide
- Tokens, refresh and revoke: https://developers.hubspot.com/docs/api-reference/latest/authentication/manage-oauth-tokens.md
- Scopes: https://developers.hubspot.com/docs/apps/developer-platform/build-apps/authentication/scopes.md
- Contacts and deals: https://developers.hubspot.com/docs/api-reference/latest/crm/objects/contacts/guide.md
- Search, limit 200, 5 requests a second: https://developers.hubspot.com/docs/api-reference/latest/crm/search-the-crm.md
- Notes and their associations: https://developers.hubspot.com/docs/api/crm/notes
- Rate limits: https://developers.hubspot.com/docs/api/usage-details
- Webhook signing v3: https://developers.hubspot.com/docs/apps/developer-platform/build-apps/authentication/request-validation.md

## Open points, held as data for the smoke test

1. The token path family: 2026-09 or 2026-03. Both are package data in the `signIn` block.
2. The notes path `POST /crm/objects/2026-09/notes` is inferred from the contacts and deals pattern, and HubSpot lists no notes scope, so notes are reached through the contacts and deals scopes. If notes need more, that is a new owner decision.
3. Whether the refresh token rotates: it is treated as not rotating, and a refresh token a renewal returns is stored over the old one.

Run `test/connector-hubspot-smoke.test.ts` from the repository with `HUBSPOT_SMOKE_CLIENT_ID`, `HUBSPOT_SMOKE_CLIENT_SECRET`, `HUBSPOT_SMOKE_REFRESH_TOKEN` and `HUBSPOT_SMOKE_CONTACT` set. It renews the sign-in and reads the test contact, and settles the first and third. It writes nothing unless `HUBSPOT_SMOKE_WRITE=1` is set as well; only then does it write a note on the test contact and read it back, which settles the second. It never revokes the sign-in. If it reports that the refresh token rotated, sign in again for a new one.

## Check it

Run `npm test`. It runs the Baori connector suite on this folder.

## Registering the webhook

The guard does not register this webhook. Set this target URL in the HubSpot app's webhook settings and subscribe to the events below. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
