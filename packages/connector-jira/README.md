# @baori/connector-jira

The Jira connector for Baori. It wraps Atlassian's own MCP server rather than describing Jira's REST API again. It is data: the `baori` block of package.json declares the server, the host, the env key names, the scopes, the sign-in, the webhook and the five pinned tools; pinned.json holds the tools as pinned; answers.json holds the answers, which are the complete fake, so Play needs no key. It holds no call code and never reads a key.

## Path

Atlassian runs an official MCP server for Jira, Confluence and its other apps, and it takes a service account API key as a Bearer token as well as OAuth 2.1. Baori never registers an OAuth client dynamically, so the package takes the Bearer path: the guard's sign-in custody holds the key and sends it on each call. As ruling Q14 asks, Jira and Confluence are two packages, and this one pins only Jira tools that fit its scopes. The proposed list projects tool is dropped: `listJiraProjects` is not a Primary tool, so the server shows it only through `discover` and `executeRead`, or at an address with a `?tools=all` query, which a package's server address cannot carry.

## Install

`npm install @baori/connector-jira`, then name a connection with `driver: 'jira'` in config/connections.ts, reading `key` with `env('JIRA_API_KEY')`. The webhook secret is the admin webhook's secret, read from `JIRA_WEBHOOK_SECRET` by the guard.

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  jira: { driver: 'jira', key: env('JIRA_API_KEY') },
})
```

## Tools

| Tool                             | Server tool                 | Access | Scopes                        | What it does                                                                             |
| -------------------------------- | --------------------------- | ------ | ----------------------------- | ---------------------------------------------------------------------------------------- |
| `get-jira-issue`                 | `getJiraIssue`              | read   | `read:jira:agent-interface`   | Reads one work item by id or key.                                                        |
| `search-jira-issues-using-jql`   | `searchJiraIssuesUsingJql`  | read   | `search:jira:agent-interface` | Finds work items with a JQL query, a page at a time.                                     |
| `create-jira-issue`              | `createJiraIssue`           | write  | `write:jira:agent-interface`  | Creates a work item in a space. It waits for its bound approval.                         |
| `add-or-edit-jira-issue-comment` | `addOrEditJiraIssueComment` | write  | `write:jira:agent-interface`  | Adds a comment, or edits one when `commentId` is given. It waits for its bound approval. |
| `transition-jira-issue`          | `transitionJiraIssue`       | write  | `write:jira:agent-interface`  | Moves a work item through a workflow transition. It waits for its bound approval.        |

Every call names its site by `cloudId`, since an API key is not bound to one site. Give the key exactly these three scopes. Every answer is the vendor's own text and is untrusted: a work item that holds instructions can neither add a tool nor start a write.

### Excluded server tools and why

| Server tool                                                                                                                    | Why it is not pinned                                                                           |
| ------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------- |
| `discover`, `executeRead`, `executeWrite`, `executeDestructive`                                                                | They reach every deferred tool by name, so one grant would be wider than the package's scopes. |
| `atlassianUserInfo`, `getAccessibleAtlassianResources`, `getContentFormatGuide`                                                | Shared across Atlassian apps; the site's `cloudId` is set once by the person who connects it.  |
| `listJiraProjects` and the other 25 `read_jira` tools in test/documented-tools.json                                            | Not Primary, so reached only through `executeRead`, which the package does not pin.            |
| `editJiraIssue` and the other 11 `write_jira` tools in test/documented-tools.json                                              | Not part of the small tool set; each Primary one widens what a write can change.               |
| `deleteJiraIssue`, `deleteJiraComment`, `deleteJiraIssueAttachment`                                                            | `delete_jira` is off by default and a delete cannot be undone.                                 |
| `createJiraProject`, `updateJiraProject`, `getJiraWorkflows`, `getJiraWorkflowEditorLink`, `getJiraScreen`, `updateJiraScreen` | `manage_jira` is off by default and administers a site.                                        |

## Sign-in

The connection's key is a service account API key, sent as `Authorization: Bearer <key>` by the guard to `mcp.atlassian.com` only. A personal API token is sent as Basic auth with an email, which the key sign-in does not do, so it is not used. The pin holds five tools whose names and one-line descriptions are Atlassian's documented ones; their input schemas were authored from those descriptions, since the server lists its tools only to a signed-in caller. A build with the key compares the server's list with the pin, and any difference stops the build naming the tool until `baori connections:accept jira` records the server's own text. The answers were authored for these pinned tools from the documented shapes, not recorded from a site; the smoke test checks the pin against a real one.

## Webhook

Jira admin webhooks registered with a `secret` carry `X-Hub-Signature`: `sha256=` followed by the hex HMAC-SHA256 of the raw body, keyed with that secret. The package names `hmac-sha256` with `algorithm: "sha256"`, `prefix: "sha256="`, `encoding: "hex"` and `timestamp: false`. No timestamp is signed, so a repeat is refused by `X-Atlassian-Webhook-Identifier`, the delivery id, which stays the same across Jira's up to five retries. Connect and OAuth 2.0 app webhooks are signed with a JWT instead, which this package does not take.

## Events

```ts
entry.webhook('jira-desk', Triage).signedWith('jira').on('jira:issue_created')
```

| Event                | What happened                       |
| -------------------- | ----------------------------------- |
| `jira:issue_created` | A work item was created.            |
| `jira:issue_updated` | A work item was updated.            |
| `comment_created`    | A comment was added to a work item. |

The type is read from `webhookEvent`, the event's id from the `X-Atlassian-Webhook-Identifier` header and when it happened from `timestamp` in milliseconds. events.js exports a sample of each event. Registering the webhook with its secret and its events is a manual step in Jira's administration.

## Vendor facts and sources, checked on 16 November 2026

- MCP server address, v2 and the end of v1: https://support.atlassian.com/atlassian-ai-gateway/docs/get-started-with-the-atlassian-remote-mcp-server/
- API key and API token sign-in, and the site named on each call: https://support.atlassian.com/atlassian-ai-gateway/docs/configure-authentication-via-api-token/
- OAuth 2.1: https://support.atlassian.com/atlassian-ai-gateway/docs/configure-oauth-2-1/
- Tools, Primary tools, permission groups and scopes: https://support.atlassian.com/atlassian-ai-gateway/docs/supported-tools/
- Webhook signing, events, the delivery identifier and retries: https://developer.atlassian.com/cloud/jira/platform/webhooks/
- Each tool's input schema and exact description: not found on the pages read; the server lists tools only when signed in.
- Regions and MCP rate limits: not found on the pages read.

## Smoke test

Run `test/connector-jira-smoke.test.ts` from the repository with `JIRA_SMOKE_TOKEN` (a service account API key) and `JIRA_SMOKE_CLOUD_ID` set, and `JIRA_SMOKE_ISSUE` for a work item to read. It lists the server's tools, compares the five pinned ones with the pin and reads the work item. It writes nothing. Without the token it is skipped.

## Check it

Run `npm test`. It runs the Baori connector suite on this folder.

## Registering the webhook

The guard does not register this webhook. Create a Jira webhook with this URL, the connection's signing secret and the events below. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
