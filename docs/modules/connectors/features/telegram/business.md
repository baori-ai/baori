# Telegram

A business that talks with its customers through a Telegram bot can let an agent send a text to one chat and read a chat's details, and can start an agent when a customer messages the bot or edits a message it knows. Each send waits for a person to approve the exact chat and text shown to them.

- **Signing in.** The connection holds the bot token @BotFather gave, read from `TELEGRAM_BOT_TOKEN`. Telegram takes it in the address of every call, so the guard puts it there as it sends the call to `api.telegram.org` and nowhere else, and takes it out of every sentence, event and log line.
- **Permissions.** Telegram has no scopes: a token can call every method of its bot. Baori names its own `read` and `write`, so a grant can give an agent the chat read without the send.
- **Sending.** `send-message` sends a text of up to 4096 characters, plain or formatted as `MarkdownV2` or `HTML`. Telegram takes no idempotency key, so a send is never retried: one whose answer is lost is reported as unknown for a person to settle, and never sent twice.
- **Events.** Telegram signs no update; it sends back the secret token set on the webhook in a header, which the guard compares with `TELEGRAM_WEBHOOK_SECRET`. A new message starts `message.received` and an edited one `message.edited`. Each update's `update_id` makes a repeat start nothing.
- **Untrusted text.** Every message text, name, title and chat description is written by people: it never adds a tool or starts a write.
- **Personal data.** Names, usernames and message texts are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool, the send included, so an agent plays with no key.

Not in this package: `getUpdates`, which cannot run while a webhook is set, media, keyboards, edits, reactions, payments and group administration.
