# @baori/connector-linear

The Linear connector for Baori. It wraps Linear's own MCP server rather than describing Linear's GraphQL API again. It is data: the `baori` block of package.json declares the server, the host, the env key names, the scopes, the sign-in, the webhook and the six pinned tools; pinned.json holds the tools as pinned; answers.json holds the answers, which are the complete fake, so Play needs no key. It holds no call code and never reads a key.

## Path

Linear runs an official remote MCP server at `https://mcp.linear.app/mcp`. Its interactive setup uses OAuth 2.1 with dynamic client registration, and it also takes a Linear API key or an OAuth access token directly as `Authorization: Bearer <token>`. Baori never registers an OAuth client dynamically, so the package takes the Bearer path with an API key: the guard's sign-in custody holds the key and sends it on each call. The GraphQL API at `api.linear.app/graphql` is not used, since the server already gives the tools the package needs.

## Install

`npm install @baori/connector-linear`, then name a connection with `driver: 'linear'` in config/connections.ts, reading `key` with `env('LINEAR_API_KEY')`. The webhook secret is the webhook's signing secret, read from `LINEAR_WEBHOOK_SECRET` by the guard.

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  linear: { driver: 'linear', key: env('LINEAR_API_KEY') },
})
```

## Tools

| Tool             | Server tool      | Access | Scopes            | What it does                                                                    |
| ---------------- | ---------------- | ------ | ----------------- | ------------------------------------------------------------------------------- |
| `get-issue`      | `get_issue`      | read   | `read`            | Reads one issue by id or identifier, such as ENG-7.                             |
| `list-issues`    | `list_issues`    | read   | `read`            | Lists or searches issues by team, state, assignee or a query, a page at a time. |
| `list-teams`     | `list_teams`     | read   | `read`            | Lists the workspace's teams, so an issue can name one.                          |
| `create-issue`   | `create_issue`   | write  | `issues:create`   | Creates an issue in a team. It waits for its bound approval.                    |
| `update-issue`   | `update_issue`   | write  | `issues:create`   | Moves an issue to another status; the pin takes only `id` and `state`.          |
| `create-comment` | `create_comment` | write  | `comments:create` | Adds a comment to an issue. It waits for its bound approval.                    |

Give the API key only the Read, Create issues and Create comments permissions, the API key form of these three OAuth scopes; it never needs `write` or `admin`. Every answer is the vendor's own text and is untrusted: an issue that holds instructions can neither add a tool nor start a write.

### Excluded server tools and why

| Server tool                                       | Why it is not pinned                                                              |
| ------------------------------------------------- | --------------------------------------------------------------------------------- |
| Project, cycle, document, label and user tools    | Outside the small issue tool set, and some need the wider `write` scope.          |
| Any delete or archive tool                        | A delete cannot be undone, and none is part of the proposed tool set.             |
| `update_issue` fields other than `id` and `state` | The pin narrows the input to a status change, the one write the scope list names. |

The server's full tool list is not published on Linear's pages, so this table names kinds of tools rather than each name.

## Sign-in

The connection's key is a Linear API key, sent as `Authorization: Bearer <key>` by the guard to `mcp.linear.app` only. The pin holds six tools whose names, descriptions and input schemas were authored, not recorded: Linear's pages say the server has tools for finding, creating and updating issues, projects and comments, but list no tool by name, and the server lists its tools only to a signed-in caller. A build with the key compares the server's list with the pin, and any difference stops the build naming the tool until `baori connections:accept linear` records the server's own text. The answers were authored for these pinned tools, not recorded from a workspace; the smoke test checks the pin against a real one.

## Webhook

Linear sends `Linear-Signature` on every webhook: the hex HMAC-SHA256 of the raw body, keyed with the webhook's signing secret. The package names `hmac-sha256` with `algorithm: "sha256"`, `encoding: "hex"`, no prefix and `timestamp: false`, since no timestamp is signed apart from the body. The body's `webhookTimestamp` is when the webhook was sent, in milliseconds, and Linear recommends refusing one more than a minute old; the guard instead refuses a repeat by `Linear-Delivery`, the delivery id. Linear retries a failed delivery up to three times, after a minute, an hour and six hours.

## Events

```ts
entry.webhook('linear-desk', Triage).signedWith('linear').on('Issue', 'Comment')
```

| Event     | What happened                                                               |
| --------- | --------------------------------------------------------------------------- |
| `Issue`   | An issue was created, updated or removed; `action` says which.              |
| `Comment` | A comment on an issue was created, updated or removed; `action` says which. |

The type is read from `type`, the event's id from the `Linear-Delivery` header and when it happened from `createdAt`. events.js exports a sample of each event. Creating the webhook, with its URL and the Issue and Comment resource types, is a manual step in Linear's API settings, or a `webhookCreate` call by an admin.

## Vendor facts and sources, checked on 17 November 2026

- MCP server address, Streamable HTTP, the read-only address and OAuth 2.1: https://linear.app/docs/mcp
- API key or OAuth token as `Authorization: Bearer`, and a key with only the Read permission: https://linear.app/docs/mcp
- OAuth scopes `read`, `write`, `issues:create`, `comments:create` and `admin`: https://linear.app/developers/oauth-2-0-authentication
- Webhook signing, `Linear-Signature`, `Linear-Delivery`, `webhookTimestamp`, the payload fields and retries: https://linear.app/developers/webhooks
- Each tool's name, description and input schema: not found on the pages read; the server lists tools only when signed in.
- Whether `Linear-Delivery` stays the same across retries of one delivery: not found on the pages read.
- MCP rate limits: not found on the pages read.

## Smoke test

Run `test/connector-linear-smoke.test.ts` from the repository with `LINEAR_SMOKE_TOKEN` (a Linear API key) and `LINEAR_SMOKE_ISSUE` (an issue identifier, such as ENG-7) set. It lists the server's tools, compares the six pinned ones with the pin and reads the issue. It writes nothing. Without the token it is skipped.

## Check it

Run `npm test`. It runs the Baori connector suite on this folder.

## Registering the webhook

The guard does not register this webhook. Create a Linear webhook with this URL for the resource types of the events below, as a workspace admin. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
