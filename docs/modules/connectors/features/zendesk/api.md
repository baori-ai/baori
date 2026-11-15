# Zendesk tickets: the API

| Tool                   | Access | Scope           | Input                                                                       | Output                                                                |
| ---------------------- | ------ | --------------- | --------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| `get-ticket`           | read   | `tickets:read`  | `ticket_id`                                                                 | The ticket with its subject, description, status, requester and dates |
| `list-ticket-comments` | read   | `tickets:read`  | `ticket_id`, `page[size]` (at most 100), `page[after]`                      | At most 100 comments oldest first, and the cursor of the next page    |
| `search-tickets`       | read   | `read`          | `status`, `requester`, `text`, `created_since`, `updated_since`, `page`     | Tickets newest first, and whether more exist past the 1000-result cap |
| `add-comment`          | write  | `tickets:write` | `ticket_id`, `ticket.comment.body`, `ticket.comment.public` (default false) | The updated ticket                                                    |
| `update-status`        | write  | `tickets:write` | `ticket_id`, `ticket.status` (one of the connection's `statuses`)           | The updated ticket                                                    |

| Setting in `config/connections.ts` | What it takes                                                                                                                                          |
| ---------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `driver`                           | `zendesk`                                                                                                                                              |
| `site`                             | The account's host, one label followed by `.zendesk.com`, such as `acme-shop.zendesk.com`                                                              |
| `clientId`, `clientSecret`         | `env('ZENDESK_CLIENT_ID')`, `env('ZENDESK_CLIENT_SECRET')`: the OAuth client the owner made in Zendesk's Admin Center                                  |
| `statuses`                         | Optional plain list of the states `update-status` may set, from `new`, `open`, `pending`, `hold`, `solved`, `closed`; default every state but `closed` |

A webhook connection that receives Zendesk events names `ZENDESK_WEBHOOK_SECRET` and the `hmac-sha256` scheme; see [webhooks](../../../../instructions/webhooks/README.md).
