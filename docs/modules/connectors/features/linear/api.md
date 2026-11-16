# Linear: the API

Driver `linear` from `@baori/connector-linear`, a wrapper of Linear's MCP server at `https://mcp.linear.app/mcp`. Settings: `key` through `env('LINEAR_API_KEY')`, a Linear API key sent as a Bearer token. The webhook secret is `LINEAR_WEBHOOK_SECRET`.

| Tool             | Access | Scopes            | Input                                                                                   |
| ---------------- | ------ | ----------------- | --------------------------------------------------------------------------------------- |
| `get-issue`      | read   | `read`            | `id`, an issue id or identifier such as ENG-7                                           |
| `list-issues`    | read   | `read`            | optional `query`, `team`, `state`, `assignee`, `limit` and `cursor`                     |
| `list-teams`     | read   | `read`            | optional `query`, `limit` and `cursor`                                                  |
| `create-issue`   | write  | `issues:create`   | `title`, `team`, optional `description`, `assignee`, `priority`, `state` and `parentId` |
| `update-issue`   | write  | `issues:create`   | `id`, `state`                                                                           |
| `create-comment` | write  | `comments:create` | `issueId`, `body`, optional `parentId` to reply                                         |

Each answer is the server's text under `text`. The tool names and input schemas were authored, since Linear's pages list none; the first build with a key compares them with the server's list and stops until `baori connections:accept linear` records the server's own. A webhook entry `entry.webhook('<source>', Agent).signedWith('linear').on('Issue', 'Comment')` checks `Linear-Signature`, the bare hex HMAC-SHA256 of the raw body, under `hmac-sha256` with no timestamp; `Linear-Delivery` is the delivery id. See [webhooks](../../../../instructions/webhooks/README.md).
