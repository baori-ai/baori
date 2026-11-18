# Telegram: research and path

Research step R-telegram, done before any code. Every fact below was read on Telegram's own pages on 17 November 2026, at Bot API 10.4. A fact not found there is written as not found.

## Path

The HTTP executor on the Bot API. Telegram publishes no MCP server: none is named on the Bot API, bots, bot features, FAQ or webhooks pages. So the package names the two methods it needs.

## Vendor facts

| Fact                                                                                                                                                                                                                                    | Source                                                                                                                             |
| --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| Every call is `https://api.telegram.org/bot<token>/METHOD_NAME`, by GET or POST, with JSON among the four ways to pass parameters                                                                                                       | [making requests](https://core.telegram.org/bots/api#making-requests)                                                              |
| An answer is `{ok, result}` or `{ok: false, description, error_code}`, and some errors carry `parameters`                                                                                                                               | [making requests](https://core.telegram.org/bots/api#making-requests)                                                              |
| `parameters.retry_after` is the seconds to wait after flood control                                                                                                                                                                     | [ResponseParameters](https://core.telegram.org/bots/api#responseparameters)                                                        |
| `sendMessage` takes `chat_id` (Integer or String, or `@username`) and `text` of 1 to 4096 characters after entities parsing, with an optional `parse_mode`                                                                              | [sendMessage](https://core.telegram.org/bots/api#sendmessage)                                                                      |
| The parse modes are MarkdownV2, HTML and the legacy Markdown                                                                                                                                                                            | [formatting options](https://core.telegram.org/bots/api#formatting-options)                                                        |
| `getChat` takes `chat_id` and answers a ChatFullInfo with `id`, `type`, `title`, `username`, `first_name`, `last_name` and more                                                                                                         | [getChat](https://core.telegram.org/bots/api#getchat)                                                                              |
| `getUpdates` and webhooks are mutually exclusive; `getUpdates` does not work while a webhook is set; updates are kept at most 24 hours                                                                                                  | [getting updates](https://core.telegram.org/bots/api#getting-updates), [getUpdates](https://core.telegram.org/bots/api#getupdates) |
| `setWebhook` takes `secret_token`, 1 to 256 of `A-Z`, `a-z`, `0-9`, `_` and `-`, sent back in `X-Telegram-Bot-Api-Secret-Token` on every update; a failed delivery is repeated a reasonable number of times; ports 443, 80, 88 and 8443 | [setWebhook](https://core.telegram.org/bots/api#setwebhook)                                                                        |
| An update has `update_id`, which lets a webhook ignore repeats, and at most one optional field such as `message` or `edited_message`                                                                                                    | [Update](https://core.telegram.org/bots/api#update)                                                                                |
| One message per second in a chat, 20 per minute in a group, about 30 per second in bulk, then 429                                                                                                                                       | [FAQ](https://core.telegram.org/bots/faq)                                                                                          |
| Scopes or permissions on a bot token                                                                                                                                                                                                    | not found: a token calls every method of its bot                                                                                   |
| An idempotency key on `sendMessage`                                                                                                                                                                                                     | not found on the Bot API page                                                                                                      |

## Choices

- **The key in the address (guard change, additive).** No sign-in put a key in the path. A key sign-in may now say `path: true` with a `prefix`: the guard puts the prefix and the key as the first segment of each call's path as it signs the call, so the API description and the guard's log never hold it. The key is a secret as every key is, so any address an error prints shows `[TELEGRAM_BOT_TOKEN removed]`, and its `%3A` spelling is taken out too. A key with anything but letters, digits, colon, underscore and hyphen is refused before a call leaves.
- **A shared secret header (guard change, additive).** No scheme compared a header with a secret. The `secret-header` scheme reads the header the webhook names, which must be there once, and compares it with the secret in constant time over a hash of each.
- **An event typed by which key it holds (guard change, additive).** The present-or-absent typing added for Twilio now counts a field holding an object as present, so `edited_message` types an edit.
- **Two tools, two methods.** Each has its own path and takes only its own fields. `getUpdates` is left out because it cannot run with the webhook.
- **Scopes of its own.** `read` and `write`, as the Twilio and WooCommerce packages name.
- **Never retried.** No idempotency key, so `send-message` declares `accepted: false`; a 429 ends it at once. The guard does not read `retry_after` from the body; a 429 to `get-chat` is retried with the guard's backoff.

## Unconfirmed

- Whether a 429 carries a `Retry-After` header.
- Whether a numeric `chat_id` sent as a JSON string is always read as the number.
- The 5 to 32 character username length the `chat_id` pattern takes; the Bot API page does not state it.
- How many times Telegram repeats an update before it gives up.

## Webhook registration

Read on 17 November 2026 on [https://core.telegram.org/bots/api](https://core.telegram.org/bots/api). The Bot API lists setWebhook, called with the bot's token, taking url, secret_token and allowed_updates. It sets one address per bot and lists nothing, so it does not fit the list, create and update registration here; registering through it is filed as follow-up.

The guard does not register it; `baori doctor --console <address>` and `baori connect` print the exact address and events to paste. Call setWebhook for the bot with this url, secret_token set to the connection's signing secret, and allowed_updates for the events below.
