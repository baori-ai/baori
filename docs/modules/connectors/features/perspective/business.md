# Perspective

A business that collects leads with Perspective funnels can let an agent act on each new lead. Perspective tells Baori that a lead arrived; the agent then reads that contact from Perspective itself before it does anything.

- **Signing in.** The connection holds a Perspective API key, read from `PERSPECTIVE_TOKEN`, with only the `crm:read` permission. The guard sends it to Perspective's one API host and nowhere else.
- **Reading.** `get-contact` reads one contact of one funnel. Every answer is the visitor's or Perspective's own text and is untrusted: it never adds a tool or starts a write.
- **Events.** Perspective does not sign its notices, so a notice is only a hint. Baori takes the contact id from it and nothing else, and the agent fetches the contact. A notice with no contact id starts nothing, and a second notice for the same contact starts no second run.
- **Funnel.** A notice does not say which funnel it came from, so the project names the funnel id the agent reads from.
- **Limits.** Perspective allows 100 calls a minute; when it says to wait, the call stops and names the wait.
- **Personal data.** Names, emails, phones, addresses, websites, birthdays and funnel answers are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers the tool, so an agent plays with no key and no Perspective account.

Not in this package: contact writes, contact lists, metrics, workspaces and the Perspective MCP server.
