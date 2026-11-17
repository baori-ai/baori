# Telegram: the API

Driver `telegram` from `@baori/connector-telegram`, on the Telegram Bot API 10.4 at `https://api.telegram.org`. Setting: `key` through `env('TELEGRAM_BOT_TOKEN')`, which the guard puts in the address as `/bot<token>/<method>` and never in a header. Bodies are JSON.

| Tool           | Access | Scope   | Call                | Input                                                                                                           |
| -------------- | ------ | ------- | ------------------- | --------------------------------------------------------------------------------------------------------------- |
| `send-message` | write  | `write` | `POST /sendMessage` | `chat_id` (a numeric id or `@username`), `text` (1 to 4096), `parse_mode` (`MarkdownV2` or `HTML`, or left out) |
| `get-chat`     | read   | `read`  | `GET /getChat`      | `chat_id` in the query                                                                                          |

A tool takes only the fields in its row and refuses any other before a request. A `chat_id` holding a slash, a question mark or a space is refused. A send answers `{ok, result}` with the sent message; a chat read answers `{ok, result}` with the chat's `id`, `type`, `title` or names, `username` and `description`. No idempotency key is sent, and a 429 to a send is never sent again.

A webhook entry `entry.webhook('<source>', Agent).signedWith('telegram').on('message.received')` takes Telegram's updates under the `secret-header` scheme: `X-Telegram-Bot-Api-Secret-Token` must equal `TELEGRAM_WEBHOOK_SECRET`, compared in constant time. The delivery id is `update_id`. An update holding `edited_message` is `message.edited`; any other is `message.received`. Set the webhook's `secret_token` to the same value and its `allowed_updates` to `["message", "edited_message"]`. See [webhooks](../../../../instructions/webhooks/README.md).
