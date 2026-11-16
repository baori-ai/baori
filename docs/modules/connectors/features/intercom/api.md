# Intercom: the API

Driver `intercom` from `@baori/connector-intercom`, a wrapper of Intercom's MCP server at `https://mcp.intercom.com/mcp`. Settings: `key` through `env('INTERCOM_ACCESS_TOKEN')`, sent as a Bearer token. The webhook secret is `INTERCOM_CLIENT_SECRET`.

| Tool                   | Access | Scopes                               | Input                                                                                  |
| ---------------------- | ------ | ------------------------------------ | -------------------------------------------------------------------------------------- |
| `get-contact`          | read   | `read_users_companies`               | `id`                                                                                   |
| `search-conversations` | read   | `read_conversations`                 | Filters such as `ids`, `state`, `source_author_email`, `per_page` and `starting_after` |
| `get-conversation`     | read   | `read_conversations`                 | `id`: a number, `conversation_<n>` or an Inbox address                                 |
| `add-internal-note`    | write  | `write_conversations`, `read_admins` | `conversation_id`, `body` in HTML or plain text                                        |

Each answer is the server's text under `text`. A webhook entry `entry.webhook('<source>', Agent).signedWith('intercom').on('conversation.user.created')` checks `X-Hub-Signature` as `sha1=` and the hex HMAC-SHA1 of the raw body under `hmac-sha256` with `algorithm: "sha1"` and no timestamp; the notification `id` is the delivery id. See [webhooks](../../../../instructions/webhooks/README.md).
