# Jira: the API

Driver `jira` from `@baori/connector-jira`, a wrapper of Atlassian's MCP server at `https://mcp.atlassian.com/v2/mcp`. Settings: `key` through `env('JIRA_API_KEY')`, a service account API key sent as a Bearer token. The webhook secret is `JIRA_WEBHOOK_SECRET`.

| Tool                             | Access | Scopes                        | Input                                                                                                        |
| -------------------------------- | ------ | ----------------------------- | ------------------------------------------------------------------------------------------------------------ |
| `get-jira-issue`                 | read   | `read:jira:agent-interface`   | `cloudId`, `issueIdOrKey`, optional `fields`                                                                 |
| `search-jira-issues-using-jql`   | read   | `search:jira:agent-interface` | `cloudId`, `jql`, optional `fields`, `maxResults` and `nextPageToken`                                        |
| `create-jira-issue`              | write  | `write:jira:agent-interface`  | `cloudId`, `projectKey`, `issueTypeName`, `summary`, optional `description`, `assignee_account_id`, `parent` |
| `add-or-edit-jira-issue-comment` | write  | `write:jira:agent-interface`  | `cloudId`, `issueIdOrKey`, `commentBody`, optional `commentId` to edit                                       |
| `transition-jira-issue`          | write  | `write:jira:agent-interface`  | `cloudId`, `issueIdOrKey`, `transition.id`                                                                   |

Each answer is the server's text under `text`. The input schemas were authored from Atlassian's documented descriptions; the first build with a key compares them with the server's list and stops until `baori connections:accept jira` records the server's own. A webhook entry `entry.webhook('<source>', Agent).signedWith('jira').on('jira:issue_created')` checks `X-Hub-Signature` as `sha256=` and the hex HMAC-SHA256 of the raw body under `hmac-sha256` with no timestamp; `X-Atlassian-Webhook-Identifier` is the delivery id. See [webhooks](../../../../instructions/webhooks/README.md).
