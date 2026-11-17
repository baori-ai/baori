# Mailchimp

A business that keeps its newsletter audience in Mailchimp can let an agent read an audience, look a person up by email, add them or update their details and status, tag or untag them, and list the campaigns sent. Each write waits for a person to approve the exact member and fields shown to them.

- **Signing in.** The connection holds an API key, read from `MAILCHIMP_API_KEY`, and names its account's data centre host, such as `us21.api.mailchimp.com` for a key ending in `-us21`. Every call goes to that one host and no other.
- **Permissions.** A Mailchimp key has no scopes: it can do everything its user can. Baori names its own `read` and `write`, so a grant can give an agent the reads without the writes.
- **Members.** `get-member` and `upsert-member` take the email address, so the agent never computes a hash. `upsert-member` adds a person with the status given for a new member, or updates one already there; `pending` sends Mailchimp's own confirmation email to that one person. `tag-member` takes the member's id, which `get-member` answers.
- **No campaign send.** Sending a campaign emails a whole audience at once and cannot be undone, a broadcast far wider than one action, so no tool sends, schedules or creates a campaign. `list-campaigns` only reads them.
- **Events.** None. Mailchimp's list webhooks post forms, signed only when a webhook is made with signing, in a form the guard does not yet read, and with no delivery id.
- **Untrusted text.** Merge fields, names and subject lines are written by people: they never add a tool or start a write.
- **Personal data.** Email addresses, their hashes, names and merge fields are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool, the writes included, so an agent plays with no key.

Not in this package: campaign send, schedule, create and test, member delete and archive, interests, marketing permissions, batch calls and webhooks.
