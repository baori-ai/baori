# WhatsApp

A business that talks with its customers on WhatsApp, through the WhatsApp Business Platform (Meta's Cloud API), can let an agent send a text or an approved template to one person and mark a received message as read, and can start an agent when a customer messages in or when a sent message is delivered, read or fails. Each send waits for a person to approve the exact number and text shown to them.

- **Signing in.** The connection holds a system user access token read from `WHATSAPP_ACCESS_TOKEN`, sent as a Bearer token to `graph.facebook.com` and nowhere else, and names its business phone number id in its `account` setting. Every call sends from that number only.
- **Permissions.** The token needs `whatsapp_business_messaging`, to send messages and receive message webhooks. `whatsapp_business_management` is only for the one-time setup, such as subscribing the app to the account, done outside Baori.
- **Sending.** `send-text` sends a free-form text, which Meta delivers only inside the 24-hour customer service window that opens when the person last messaged or called. `send-template` sends an approved template with text parameters, which may start a conversation. `mark-read` marks a received message read. Meta takes no idempotency key, so a send is never retried: one whose answer is lost is reported as unknown for a person to settle, and never sent twice.
- **Events.** Meta signs every webhook with the app secret, read from `WHATSAPP_APP_SECRET`. A customer's message starts `message.received`, and each status of a sent message starts `message.status`. The guard answers Meta's one-time callback check with `WHATSAPP_VERIFY_TOKEN`.
- **Untrusted text.** Every message text and profile name is the customer's own: it never adds a tool or starts a write.
- **Personal data.** Phone numbers, names and message texts are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool, the sends included, so an agent plays with no key.

Not in this package: media, interactive, location and reaction messages, group messages, template management, phone number registration, and Meta's WhatsApp Business Tools MCP server.
