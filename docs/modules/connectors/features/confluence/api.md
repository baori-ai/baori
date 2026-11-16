# Confluence: the API

Driver `confluence` from `@baori/connector-confluence`, a wrapper of Atlassian's MCP server at `https://mcp.atlassian.com/v2/mcp`. Settings: `key` through `env('CONFLUENCE_API_KEY')`, a service account API key sent as a Bearer token. There is no webhook.

| Tool                        | Access | Scopes                              | Input                                                                 |
| --------------------------- | ------ | ----------------------------------- | --------------------------------------------------------------------- |
| `get-confluence-content`    | read   | `read:confluence:agent-interface`   | `cloudId`, `contentId`                                                |
| `search-confluence`         | read   | `search:confluence:agent-interface` | `cloudId`, `cql`, optional `limit` and `cursor`                       |
| `create-confluence-content` | write  | `write:confluence:agent-interface`  | `cloudId`, `spaceId`, `title`, `body`, optional `parentId`            |
| `update-confluence-content` | write  | `write:confluence:agent-interface`  | `cloudId`, `contentId`, `body`, optional `title` and `versionMessage` |

Each answer is the server's text under `text`. The input schemas were authored from Atlassian's documented descriptions; the first build with a key compares them with the server's list and stops until `baori connections:accept confluence` records the server's own.
