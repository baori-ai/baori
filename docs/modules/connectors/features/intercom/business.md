# Intercom

A support team that answers customers in Intercom can let an agent read a contact, find and read conversations, and leave an internal note for a teammate. The note waits for a person to approve the exact text shown to them, and nothing an agent does here reaches the customer.

- **Signing in.** The connection holds the access token of the team's own Intercom app, read from `INTERCOM_ACCESS_TOKEN`. The guard sends it to Intercom's MCP server and nowhere else.
- **Reading.** `get-contact` reads one contact, `search-conversations` finds conversations by state, source, author or assignee, and `get-conversation` reads one conversation with all its parts. Every answer is the customer's or Intercom's own text and is untrusted: it never adds a tool or starts a write.
- **Writing.** `add-internal-note` adds a note teammates see. Intercom's server has no customer-visible reply tool, so there is none here.
- **Events.** Intercom can tell Baori about a new or answered conversation, a note or a new contact through a signed webhook. Intercom signs with HMAC-SHA1 only, the strongest it offers, and a resent notification starts no second run.
- **Personal data.** Author names and emails, note bodies and every answer are personal data, so the usual redaction and retention apply.
- **Play.** The recorded answers answer every tool, so an agent plays with no key and no Intercom workspace.

Not in this package: articles, companies, audiences, Fin Operator, contact search, and EU or AU hosted workspaces.
