# @baori/connector-telegram

The Telegram connector for Baori, on the Telegram Bot API. It is data: the `baori` block of package.json declares the host, the bot token, its read and write scopes, the shared secret webhook and its two tools; openapi.json describes the two Bot API methods they call, each with its own fields; fake.js answers every tool on fakes, so Play needs no key. It holds no call code and never reads a key.

Vendor facts were read on Telegram's own pages on 17 November 2026, at Bot API 10.4.

## Path

The HTTP executor on `https://api.telegram.org`, with JSON bodies ([Bot API, making requests](https://core.telegram.org/bots/api#making-requests)).

Telegram publishes no MCP server. Its bot pages ([Bot API](https://core.telegram.org/bots/api), [bots](https://core.telegram.org/bots), [bot features](https://core.telegram.org/bots/features), [FAQ](https://core.telegram.org/bots/faq), [webhooks](https://core.telegram.org/bots/webhooks)) name none, so the package takes the HTTP path.

## The token in the address

Telegram takes the bot token in the path, never in a header: `https://api.telegram.org/bot<token>/METHOD_NAME`. The package declares `signIn: { kind: 'key', path: true, prefix: 'bot' }`. The paths in openapi.json leave the token out (`/sendMessage`, `/getChat`), and the guard puts `bot` and the key as the first segment of each call's path as it sends it. The token is held as a secret, as every key is, so it is taken out of every sentence, event and log line, including any address an error prints, and its `%3A` spelling is taken out too. A key holding anything but letters, digits, colon, underscore and hyphen is refused before a call leaves, so a key cannot move a call to another method. The guard's log names the host only, never the path.

## Install

It is a workspace of this repository and private for now. A project lists it in its `dependencies`, and installing at the root links it:

```sh
npm install
```

Then name a connection of driver `telegram`:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  telegram: {
    driver: 'telegram',
    key: env('TELEGRAM_BOT_TOKEN'),
  },
})
```

`TELEGRAM_BOT_TOKEN` is the token @BotFather gives the bot. `TELEGRAM_WEBHOOK_SECRET` is the webhook's shared secret, below.

## Scopes

Telegram has no scopes: a bot token can call every method of its bot. The package names two of its own, `read` and `write`, as the Twilio and WooCommerce packages do, so a grant can give an agent the chat read without the send.

## Tools

| Tool           | Access | Scope   | Method        | What it does                                                    |
| -------------- | ------ | ------- | ------------- | --------------------------------------------------------------- |
| `send-message` | write  | `write` | `sendMessage` | Sends a text to one chat, with `MarkdownV2` or `HTML` or plain. |
| `get-chat`     | read   | `read`  | `getChat`     | Reads one chat's type, title or names, username and description |

Each tool has its own operation and takes only its own fields. `send-message` takes `chat_id`, `text` (1 to 4096 characters after entities parsing) and an optional `parse_mode`, limited to `MarkdownV2` and `HTML`; the legacy `Markdown` mode, entities, keyboards, media and business connections are left out ([sendMessage](https://core.telegram.org/bots/api#sendmessage), [formatting options](https://core.telegram.org/bots/api#formatting-options)). `get-chat` is a GET that takes only `chat_id` in the query ([getChat](https://core.telegram.org/bots/api#getchat)). A `chat_id` is a numeric id or the `@username` of a public supergroup or channel, and the pattern refuses a slash, a question mark or a space.

`getUpdates` is left out. Telegram's two ways of receiving updates are mutually exclusive, and `getUpdates` does not work while a webhook is set ([getting updates](https://core.telegram.org/bots/api#getting-updates), [getUpdates](https://core.telegram.org/bots/api#getupdates)), so the package takes updates on its webhook. Editing, reactions and media are left out too.

## Sending

Telegram documents no idempotency key, so `send-message` declares `idempotency: { accepted: false }`, as Twilio's `send-sms` and the WhatsApp sends do: a send whose answer is lost parks with its outcome unknown, and is never sent again.

## Rate limits

Telegram asks a bot to send no more than one message per second in a single chat, at most 20 messages per minute in a group, and about 30 messages per second for bulk notifications, and answers 429 when a bot goes over ([FAQ](https://core.telegram.org/bots/faq)). A 429 carries `parameters.retry_after`, the seconds to wait, in its body ([ResponseParameters](https://core.telegram.org/bots/api#responseparameters)).

The guard does not read `retry_after` from the body. A 429 to `send-message` ends the call at once and is never sent again, with the wait for the agent or person to decide. A 429 to `get-chat` is retried with the guard's own capped backoff, or with `Retry-After` when Telegram sends that header.

## Webhooks

Telegram signs no update. When the webhook is set with `setWebhook`, it takes a `secret_token` of 1 to 256 letters, digits, underscores and hyphens, and sends it back in the `X-Telegram-Bot-Api-Secret-Token` header of every update ([setWebhook](https://core.telegram.org/bots/api#setwebhook)). The package uses the guard's `secret-header` scheme: the header must be there once and equal `TELEGRAM_WEBHOOK_SECRET`, compared in constant time over a hash of each, or the delivery is refused with the one sentence that never says which part failed. Set the same value as the webhook's `secret_token`. No body or timestamp is signed, so a stale update is refused by its id alone.

The delivery id is the update's `update_id`, which Telegram says lets a webhook ignore repeated updates ([Update](https://core.telegram.org/bots/api#update)). An update holds at most one of its optional fields. One holding `edited_message` is `message.edited`; any other is `message.received`. Set `allowed_updates` to `["message", "edited_message"]` on the webhook so no other kind of update arrives typed as a new message.

Telegram repeats an update not answered with a 2XX and gives up "after a reasonable amount of attempts", keeps an update at most 24 hours, and sends webhooks only to ports 443, 80, 88 and 8443 ([setWebhook](https://core.telegram.org/bots/api#setwebhook), [getting updates](https://core.telegram.org/bots/api#getting-updates)).

## Untrusted text

Every message text, name, title and chat description is written by people, never the bot, and is untrusted: a text that holds instructions can neither add a tool nor start a write.

## Unconfirmed

- Whether Telegram sends a `Retry-After` header with a 429; its pages document only the body field.
- Whether a numeric `chat_id` sent as a JSON string is always taken as the number; Telegram types it Integer or String.
- The username length the `chat_id` pattern takes, 5 to 32 characters; the Bot API page does not state it.
- How many times Telegram repeats an update before it gives up; its page says only a reasonable amount.

## Check it

```sh
npm test --workspace packages/connector-telegram
```

## Docs

See [Connectors](../../docs/instructions/connectors/README.md) and [Writing a connector](../../docs/instructions/connectors/authoring.md).

## Registering the webhook

The guard does not register this webhook. Call setWebhook for the bot with this url, secret_token set to the connection's signing secret, and allowed_updates for the events below. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
