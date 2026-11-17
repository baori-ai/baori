# Twilio

A business that texts its customers through Twilio can let an agent send one SMS, read a message and list messages, and can start an agent when a customer texts in or when a sent message is delivered or fails. Each SMS waits for a person to approve the exact number and text shown to them.

- **Signing in.** The connection holds an API key SID and secret read from `TWILIO_API_KEY_SID` and `TWILIO_API_KEY_SECRET`, sent as basic auth to `api.twilio.com` and nowhere else, and names its Account SID in its `account` setting. Every call reaches that account only.
- **Permissions.** Twilio has no OAuth scopes. The package names its reach as `read` and `write`. For the narrowest reach, make a Restricted API key that may only read and create messages.
- **Reading.** `get-message` and `list-messages` read the account's messages. Every message body is the sender's own text and is untrusted: it never adds a tool or starts a write.
- **Sending.** `send-sms` sends one text to one person from a number of the account. Twilio takes no idempotency key, so a send is never retried: one whose answer is lost is reported as unknown for a person to settle, and never sent twice.
- **Events.** Twilio signs every webhook with the account's auth token, read from `TWILIO_AUTH_TOKEN`. An incoming text starts `message.received`, and a status change of a sent message starts `message.status`.
- **Personal data.** Phone numbers and message texts are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool, the send included, so an agent plays with no key.

Not in this package: calls, MMS media, WhatsApp templates, scheduling and cancelling messages, Lookup, Verify, and Twilio's MCP servers.
