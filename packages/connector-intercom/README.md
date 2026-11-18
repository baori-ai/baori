# @baori/connector-intercom

The Intercom connector for Baori. It wraps Intercom's own MCP server rather than describing Intercom's REST API again. It is data: the `baori` block of package.json declares the server, the host, the env key names, the scopes, the sign-in, the webhook and the four pinned tools; pinned.json holds the tools as pinned; answers.json holds the recorded answers, which are the complete fake, so Play needs no key. It holds no call code and never reads a key.

## Path

Intercom runs an official MCP server, and it accepts a Bearer access token in the Authorization header as well as OAuth with dynamic client registration. Baori never registers a client dynamically, so the package takes the Bearer path: the guard's sign-in custody holds the access token of your Intercom app and sends it on each call. Only the tools that fit the package's scopes are pinned. The proposed reply tool is dropped: the MCP server has no tool that sends a customer-visible reply, and a reply over the REST API beside the MCP tools would be a second path for one vendor.

## Install

`npm install @baori/connector-intercom`, then name a connection with `driver: 'intercom'` in config/connections.ts, reading `key` with `env('INTERCOM_ACCESS_TOKEN')`. The webhook secret is the app's client secret, read from `INTERCOM_CLIENT_SECRET` by the guard.

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  intercom: { driver: 'intercom', key: env('INTERCOM_ACCESS_TOKEN') },
})
```

## Tools

| Tool                   | Server tool            | Access | Scopes                               | What it does                                                                              |
| ---------------------- | ---------------------- | ------ | ------------------------------------ | ----------------------------------------------------------------------------------------- |
| `get-contact`          | `get_contact`          | read   | `read_users_companies`               | Reads one contact with its custom attributes, location and activity times.                |
| `search-conversations` | `search_conversations` | read   | `read_conversations`                 | Finds conversations by ids, source, author, state or assignee, at most 150 a page.        |
| `get-conversation`     | `get_conversation`     | read   | `read_conversations`                 | Reads one conversation with all its parts.                                                |
| `add-internal-note`    | `add_internal_note`    | write  | `write_conversations`, `read_admins` | Adds a note teammates see; nothing reaches the customer. It waits for its bound approval. |

The scopes are this package's names for Intercom's permissions: `read_users_companies` is Read and list users and companies, `read_conversations` is Read conversations, `write_conversations` is Write conversations and `read_admins` is Read admins, which a Bearer token needs for `add_internal_note` to attribute the note. Give the app exactly these four. Every answer is the vendor's own text and is untrusted: a conversation that holds instructions can neither add a tool nor start a write.

### Excluded server tools and why

| Server tool                                                                                                     | Why it is not pinned                                                                                             |
| --------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| `search`                                                                                                        | A query language across conversations and contacts; wider than the two typed reads it would duplicate.           |
| `fetch`                                                                                                         | Reads any object by a prefixed id, so one grant would reach every object type.                                   |
| `search_contacts`                                                                                               | Searches every contact by name, email or phone; the package reads a contact only by the id a conversation names. |
| `list_companies`, `get_company`                                                                                 | Company records are outside the support work this package serves.                                                |
| `list_articles`, `search_articles`, `get_article`, `create_article`, `update_article`                           | They need Read and write articles, which the package does not ask for.                                           |
| `list_audiences`                                                                                                | It needs Read audiences, which the package does not ask for.                                                     |
| `submit_mcp_feedback`                                                                                           | It sends text to Intercom as the signed-in admin and does no support work.                                       |
| `send_operator_message`, `get_operator_response`, `get_proposal_details`, `apply_proposals`, `reject_proposals` | The Fin Operator tools need Use Fin Operator, granted through OAuth only, never to a Bearer token.               |

## Sign-in

The connection's key is an Intercom access token, sent as `Authorization: Bearer <token>` by the guard to `mcp.intercom.com` only. No dynamic client registration is used. The pin holds the four tools exactly as the server listed them on 16 November 2026, taken with `baori connections:accept intercom --package <folder>`; test/server-tools.json records the name and hash of every tool the server listed then. A build with the token compares the server's list with the pin, and any difference stops the build naming the tool until `baori connections:accept intercom` records it. The recorded answers were written for these pinned tools, not recorded from a workspace; the smoke test checks them against a real one. EU hosted workspaces use `https://mcp.eu.intercom.com/mcp`, which this version does not reach: the mcp block names one server. AU hosted workspaces have no MCP server.

## Webhook

Intercom signs each notification with `X-Hub-Signature`: `sha1=` followed by the hex HMAC-SHA1 of the raw JSON body, keyed with the app's client secret. The package names `hmac-sha256` with `algorithm: "sha1"`, `prefix: "sha1="`, `encoding: "hex"` and `timestamp: false`. SHA-1 is accepted here only because Intercom offers nothing stronger, as ruling D-01M7JCF762A2SV7QB83V4QW192 allows; a vendor that also sends SHA-256 never has its SHA-1 signature read. No timestamp is signed, so a repeat is refused by the notification `id`, the delivery id, and Intercom resends a notification that got no 200 within 5000 ms, so duplicates and any order are expected.

## Events

```ts
entry.webhook('intercom-desk', Triage).signedWith('intercom').on('conversation.user.created')
```

| Event                        | What happened                                        |
| ---------------------------- | ---------------------------------------------------- |
| `conversation.user.created`  | A customer started a conversation.                   |
| `conversation.user.replied`  | A customer replied in a conversation.                |
| `conversation.admin.replied` | A teammate replied in a conversation.                |
| `conversation.admin.noted`   | A teammate added an internal note to a conversation. |
| `contact.user.created`       | A user contact was created.                          |

The type is read from `topic`, the event's id from `id` and when it happened from `created_at` in seconds. events.js exports a sample of each event. Subscribing the app to these topics is a manual step in the app's webhook settings, and a subscription belongs to the app, not one workspace.

## Vendor facts and sources, checked on 16 November 2026

- MCP server, its two addresses, Bearer or OAuth, its tools, their parameters and the permissions each needs: https://developers.intercom.com/docs/guides/mcp
- OAuth permissions: https://developers.intercom.com/docs/build-an-integration/learn-more/authentication/oauth-scopes
- REST hosts by region: https://developers.intercom.com/docs/build-an-integration/learn-more/rest-apis
- Webhook signing and the notification fields: https://developers.intercom.com/docs/references/webhooks/webhook-models
- Retries after 5000 ms and no order: https://developers.intercom.com/docs/webhooks/webhook-notifications
- Subscriptions belong to the app: https://developers.intercom.com/docs/webhooks/setting-up-webhooks
- The API version header name: not found on the pages read; the MCP server takes none.
- The tool list, each tool's description and input schema: the server's own list at https://mcp.intercom.com/mcp, read on 16 November 2026.

## Smoke test

Run `test/connector-intercom-smoke.test.ts` from the repository with `INTERCOM_SMOKE_TOKEN` and `INTERCOM_SMOKE_CONVERSATION` set. It lists the server's tools, compares the four pinned ones with the pin and reads the test conversation. It writes nothing. Without the token it is skipped.

## Check it

Run `npm test`. It runs the Baori connector suite on this folder.

## Registering the webhook

The guard does not register this webhook. Set this endpoint URL on the Intercom app and subscribe it to the topics below. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
