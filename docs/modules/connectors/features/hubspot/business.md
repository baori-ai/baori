# HubSpot CRM

A sales team that keeps its contacts and deals in HubSpot can let an agent read a contact or a deal, search them, update them, add a contact, and save a note on a contact or a deal. Each write waits for a person to approve the exact values shown to them.

- **Signing in.** One person signs in once with their own HubSpot account, through the guard's sign-in page. There is no static key and no Service Key. Disconnecting asks HubSpot to revoke the sign-in and always removes Baori's copy.
- **Reading.** `get-contact` reads one contact by its id or its email, `get-deal` reads one deal, and `search-contacts`, `search-deals` and `search-notes` find contacts by email, deals by the words of their name, and the notes on one contact. An unknown contact is not found and nothing is created. Contact fields are marked untrusted: they never grant, skip or change an approval.
- **Writing.** `create-contact`, `update-contact`, `update-deal` and `create-note` each wait for their bound approval. A deal's pipeline and stage take HubSpot's internal ids, never their labels. A write whose answer is lost is never sent again on its own, and a write HubSpot refuses ends with HubSpot's reason.
- **Events.** HubSpot can tell Baori about a new contact through a signed webhook. Only an event from the connection's own HubSpot account starts a run.
- **Personal data.** Names, emails, phone numbers and note bodies are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool from example contacts, deals and notes, so the [lead follow-up example](../../../lead-follow-up/index/summary.md) plays with no key and no account.

Not in this package: creating deals, reading pipelines or owners, and marketing email.
