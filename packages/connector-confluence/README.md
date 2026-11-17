# @baori/connector-confluence

The Confluence connector for Baori. It wraps Atlassian's own MCP server rather than describing Confluence's REST API again. It is data: the `baori` block of package.json declares the server, the host, the env key name, the scopes, the sign-in and the four pinned tools; pinned.json holds the tools as pinned; answers.json holds the answers, which are the complete fake, so Play needs no key. It holds no call code and never reads a key.

## Path

Atlassian runs an official MCP server for Jira, Confluence and its other apps, and it takes a service account API key as a Bearer token as well as OAuth 2.1. Baori never registers an OAuth client dynamically, so the package takes the Bearer path: the guard's sign-in custody holds the key and sends it on each call. As ruling Q14 asks, Jira and Confluence are two packages, and this one pins only the Confluence tools the server lists directly. The proposed list spaces and footer comment tools are dropped: `listConfluenceSpaces` and `createConfluenceComment` are not Primary tools, so the server shows them only through `discover` with `executeRead` or `executeWrite`, or at an address with a `?tools=all` query, which a package's server address cannot carry.

## Install

`npm install @baori/connector-confluence`, then name a connection with `driver: 'confluence'` in config/connections.ts, reading `key` with `env('CONFLUENCE_API_KEY')`.

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  confluence: { driver: 'confluence', key: env('CONFLUENCE_API_KEY') },
})
```

## Tools

| Tool                        | Server tool               | Access | Scopes                              | What it does                                                                                     |
| --------------------------- | ------------------------- | ------ | ----------------------------------- | ------------------------------------------------------------------------------------------------ |
| `get-confluence-content`    | `getConfluenceContent`    | read   | `read:confluence:agent-interface`   | Reads one page or other content by id.                                                           |
| `search-confluence`         | `searchConfluence`        | read   | `search:confluence:agent-interface` | Finds content with a CQL query, a page at a time.                                                |
| `create-confluence-content` | `createConfluenceContent` | write  | `write:confluence:agent-interface`  | Creates a page in a space, under a parent page if one is given. It waits for its bound approval. |
| `update-confluence-content` | `updateConfluenceContent` | write  | `write:confluence:agent-interface`  | Replaces a page's body, and its title if one is given. It waits for its bound approval.          |

Every call names its site by `cloudId`, since an API key is not bound to one site. Give the key exactly these three scopes. Every answer is the vendor's own text and is untrusted: a page that holds instructions can neither add a tool nor start a write.

### Excluded server tools and why

| Server tool                                                                                       | Why it is not pinned                                                                                                                            |
| ------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `discover`, `executeRead`, `executeWrite`, `executeDestructive`                                   | They reach every deferred tool by name, so one grant would be wider than the package's scopes.                                                  |
| `atlassianUserInfo`, `getAccessibleAtlassianResources`, `getContentFormatGuide`                   | Shared across Atlassian apps; the site's `cloudId` is set once by the person who connects it.                                                   |
| `listConfluenceSpaces` and the other 24 `read_confluence` tools in test/documented-tools.json     | Not Primary, so reached only through `executeRead`, which the package does not pin.                                                             |
| `createConfluenceComment` and the other 37 `write_confluence` tools in test/documented-tools.json | Not Primary, so reached only through `executeWrite`, which the package does not pin; several change permissions, public links or archive state. |

## Sign-in

The connection's key is a service account API key, sent as `Authorization: Bearer <key>` by the guard to `mcp.atlassian.com` only. A personal API token is sent as Basic auth with an email, which the key sign-in does not do, so it is not used. The pin holds four tools whose names and one-line descriptions are Atlassian's documented ones; their input schemas were authored from those descriptions, since the server lists its tools only to a signed-in caller. A build with the key compares the server's list with the pin, and any difference stops the build naming the tool until `baori connections:accept confluence` records the server's own text. The answers were authored for these pinned tools from the documented shapes, not recorded from a site; the smoke test checks the pin against a real one.

## Webhook

None. Confluence Cloud has no admin webhook signed with a shared secret: its webhooks reach only a Connect app, signed with a JWT, or a Forge app as product events. The secret signed `X-Hub-Signature` webhook is Confluence Data Center's, not Cloud's. The package declares no webhook and no events.

## Vendor facts and sources, checked on 17 November 2026

- MCP server address, v2 and the end of v1: https://support.atlassian.com/atlassian-ai-gateway/docs/get-started-with-the-atlassian-remote-mcp-server/
- API key and API token sign-in, and the site named on each call: https://support.atlassian.com/atlassian-ai-gateway/docs/configure-authentication-via-api-token/
- Tools, Primary tools, permission groups and scopes: https://support.atlassian.com/atlassian-ai-gateway/docs/supported-tools/
- Cloud webhooks reach Connect apps only, signed with a JWT: https://developer.atlassian.com/cloud/confluence/modules/webhook/
- Forge apps take Confluence product events: https://developer.atlassian.com/platform/forge/events-reference/confluence/
- Secret signed webhooks are Data Center's: https://confluence.atlassian.com/doc/managing-webhooks-1021225606.html
- Each tool's input schema and exact description: not found on the pages read; the server lists tools only when signed in.
- Regions and MCP rate limits: not found on the pages read.

## Smoke test

Run `test/connector-confluence-smoke.test.ts` from the repository with `CONFLUENCE_SMOKE_TOKEN` (a service account API key) and `CONFLUENCE_SMOKE_CLOUD_ID` set, and `CONFLUENCE_SMOKE_PAGE` for a page id to read. It lists the server's tools, compares the four pinned ones with the pin and reads the page. It writes nothing. Without the token it is skipped.

## Check it

Run `npm test`. It runs the Baori connector suite on this folder.
