# Linear: research and path

Research step R-linear, done before any code. Every fact below was read on Linear's own pages on 17 November 2026. A fact not found there is written as not found.

## Path

Wrap Linear's official MCP server. The server takes a Linear API key or an OAuth access token directly as `Authorization: Bearer <token>`, which the package's sign-in custody holds and the guard's MCP client sends, so no OAuth client is registered and the GraphQL API at `https://api.linear.app/graphql` is not described again. The package pins six tools: `get_issue`, `list_issues` and `list_teams` (read, scope `read`), `create_issue` and `update_issue` (write, scope `issues:create`) and `create_comment` (write, scope `comments:create`). It never needs `write` or `admin`. `update_issue` is pinned with only `id` and `state`, so the one write it allows is a status change.

## Vendor facts

| Fact                                                                                                                                                                                                  | Source                                                                             |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------- |
| The official MCP server is at `https://mcp.linear.app/mcp` over Streamable HTTP; `https://mcp.linear.app/mcp/readonly` exposes only read tools; `https://mcp.linear.app/sse` is a deprecated fallback | [MCP server](https://linear.app/docs/mcp)                                          |
| The interactive setup uses OAuth 2.1 with dynamic client registration; the server also takes an OAuth token or a Linear API key directly in `Authorization: Bearer <token>`                           | [MCP server](https://linear.app/docs/mcp)                                          |
| An API key with only the Read permission gives read-only access; a client that asks only for the `read` scope gets a token that cannot reach write APIs                                               | [MCP server](https://linear.app/docs/mcp)                                          |
| The server has tools for finding, creating and updating issues, projects and comments                                                                                                                 | [MCP server](https://linear.app/docs/mcp)                                          |
| An unsigned `tools/list` answers 401 with `WWW-Authenticate: Bearer` naming the scopes `read write`                                                                                                   | Seen on `https://mcp.linear.app/mcp` on 17 November 2026                           |
| OAuth scopes: `read` (always present), `write`, `issues:create` (create and update issues and their attachments), `comments:create` (create issue comments), `timeSchedule:write` and `admin`         | [OAuth 2.0 authentication](https://linear.app/developers/oauth-2-0-authentication) |
| Each tool's name, description and input schema                                                                                                                                                        | Not found on the pages read: the server lists its tools only to a signed-in caller |
| MCP rate limits                                                                                                                                                                                       | Not found on the pages read                                                        |
| Webhooks cover issues, comments, labels, projects, cycles, documents, users and more; they are made in API settings or with `webhookCreate` and `resourceTypes` such as `Issue` and `Comment`         | [Webhooks](https://linear.app/developers/webhooks)                                 |
| Every delivery carries `Linear-Delivery` (a UUID v4 for the payload), `Linear-Event` (the entity type), `Linear-Signature` and `Linear-Timestamp` (milliseconds)                                      | [Webhooks](https://linear.app/developers/webhooks)                                 |
| `Linear-Signature` is the hex HMAC-SHA256 of the raw body keyed with the webhook's signing secret; the body's `webhookTimestamp` in milliseconds should be within a minute                            | [Webhooks](https://linear.app/developers/webhooks)                                 |
| A data change body holds `action` (`create`, `update` or `remove`), `type`, `actor`, `createdAt`, `data`, `url`, `updatedFrom`, `webhookTimestamp` and `webhookId`                                    | [Webhooks](https://linear.app/developers/webhooks)                                 |
| A failed delivery is retried up to three times, after one minute, one hour and six hours                                                                                                              | [Webhooks](https://linear.app/developers/webhooks)                                 |
| Whether `Linear-Delivery` stays the same across retries of one delivery                                                                                                                               | Not found on the pages read                                                        |

## What the build needs

- The guard's existing `hmac-sha256` scheme with `algorithm: "sha256"`, `encoding: "hex"`, no prefix and `timestamp: false`, reading `Linear-Signature`. `Linear-Delivery` is the delivery id.
- Event names `Issue` and `Comment`, read from the body's `type`, which the contract's event name pattern already takes. No new scheme and no contract change.

## Webhook registration

Read on 17 November 2026 on [https://linear.app/developers/webhooks](https://linear.app/developers/webhooks). The webhooks page says to call the webhookCreate mutation and that "Only workspace admins, or OAuth applications with the admin scope, can create or read webhooks". This connection's key holds read, issues:create and comments:create, not admin, so it cannot register.

The guard does not register it; `baori doctor --console <address>` and `baori connect` print the exact address and events to paste. Create a Linear webhook with this URL for the resource types of the events below, as a workspace admin.
