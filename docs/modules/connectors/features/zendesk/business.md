# Zendesk tickets

A support team that keeps its tickets in Zendesk can let an agent read a ticket, read its comments, search tickets, add a note or a reply, and change a ticket's status. Each write waits for a person to approve the exact ticket, text and status shown to them.

- **Signing in.** One person signs in once with their own Zendesk account, through the guard's sign-in page. There is no API token and no password: Zendesk is retiring API tokens and has ended password access. Disconnecting asks Zendesk to cancel the sign-in and always removes Baori's copy.
- **Reading.** `get-ticket` reads one ticket, `list-ticket-comments` reads its comments a hundred at a time, oldest first, and `search-tickets` finds tickets by status, requester email, words, created since and updated since. Ticket text is marked untrusted: it never grants, skips or changes an approval.
- **Writing.** `add-comment` adds an internal note unless the step asks for a public reply, and the approval says which. `update-status` sets one of the states the connection allows, by default every state but closed. A write whose answer is lost is never sent again on its own.
- **Personal data.** Requester names and emails, comment bodies and ticket text are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool from example tickets, so the flow plays with no key and no account.

The wider access of search: Zendesk's search address takes only the broad `read` scope, which also lets the token read users, organizations and settings. Baori sends only ticket searches, always starting with `type:ticket`.
