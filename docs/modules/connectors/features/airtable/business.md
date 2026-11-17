# Airtable

A business that keeps its work in Airtable can let an agent list the bases its token reaches, read a base's tables and fields, list the records of a table (all of them, those in a view, or those a formula keeps), read one record, create up to 10 records at once and change cells of up to 10 existing records. Each write waits for a person to approve the exact records shown to them.

- **Signing in.** The connection holds a personal access token, read from `AIRTABLE_TOKEN`. Every call goes to `api.airtable.com` and no other host.
- **Permissions.** Airtable tokens carry scopes and a list of bases, both chosen when the token is made. The package names Airtable's own: `data.records:read`, `data.records:write`, `schema.bases:read` and `webhook:manage`, one per tool, so a grant can give an agent the reads without the writes.
- **No deletes.** The package cannot delete a record. Whether a deleted record can be restored depends on the Airtable plan, so a person deletes in Airtable.
- **Changing records.** An update changes only the cells it names; it never clears other cells and never creates a record.
- **Events.** When something a webhook watches changes, Airtable sends a ping (`webhook.ping`), signed with the webhook's MAC secret, naming only the base and the webhook. The agent it starts reads what changed with `list-webhook-payloads`. A ping for another base starts nothing.
- **Untrusted text.** Cell values, names and formulas are written by people: they never add a tool or start a write.
- **Personal data.** Cell values and the people named in changes are treated as personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool, the writes included, so an agent plays with no key.

Not in this package: deleting records, upserts, changing tables, fields or views, comments, and making or removing webhooks.
