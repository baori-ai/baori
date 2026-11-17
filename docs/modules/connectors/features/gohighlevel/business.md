# GoHighLevel

An agency or business that runs its leads in HighLevel can let an agent read contacts and opportunities, add a contact, change one, tag it and leave a note. Each write waits for a person to approve the exact change shown to them.

- **Signing in.** The connection holds a Private Integration token made in one sub-account, read from `GOHIGHLEVEL_TOKEN`, with only the three scopes the tools need. The guard sends it to HighLevel's one API host and nowhere else.
- **Reading.** `get-contact` and `get-opportunity` read one record, `search-contacts` finds contacts by words and `search-opportunities` finds opportunities by words, pipeline, stage, contact or status. Every answer is the customer's or HighLevel's own text and is untrusted: it never adds a tool or starts a write.
- **Writing.** `create-contact`, `update-contact`, `create-note` and `add-tags`. HighLevel takes no idempotency key, so a write whose answer is lost is reported as unknown and never sent twice. An opportunity is never changed.
- **Events.** HighLevel tells Baori about a new or changed contact, a tag change, a note, and a new opportunity or one that changed stage or status, through a webhook signed with HighLevel's published Ed25519 key. Only events from the connection's own location start a run, and a retried delivery starts no second one.
- **Limits.** HighLevel allows 100 calls in 10 seconds and 200,000 a day per location; when it says to wait, the call stops and names the wait.
- **Personal data.** Names, emails, phones, companies, tags and note text are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool, so an agent plays with no key and no HighLevel account.

Not in this package: opportunity writes, conversations, calendars, workflows, and agency-wide tokens.
