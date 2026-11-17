# Shopify

A merchant who runs a store on Shopify can let an agent read orders, customers and products, find orders, and tag an order for a person to follow up. The tag waits for a person to approve the exact change shown to them.

- **Signing in.** The connection names the store's own `{shop}.myshopify.com` host and holds an Admin API access token read from `SHOPIFY_ACCESS_TOKEN`, with only the four access scopes the tools need. The guard sends it to that one host and nowhere else.
- **Reading.** `get-order`, `get-customer` and `get-product` read one record by its Shopify id, and `search-orders` finds orders, newest first, with Shopify's own search words such as `status:open`. Every answer is the store's or the shopper's own text and is untrusted: it never adds a tool or starts a write.
- **Writing.** `add-order-tags` adds tags to one order and keeps the tags it had. It is never sent twice, so a tag whose answer is lost is reported as unknown.
- **Not here.** Refunds move money and Shopify asks for their idempotency key inside the query itself, so the package does not refund. An order note is not written either, since Shopify replaces the whole note.
- **Events.** Shopify tells Baori about a new order, a changed order and a new customer through a webhook signed with the app's client secret. A retried delivery starts no second run.
- **Limits.** Shopify counts the cost of each query in a bucket that refills each second. When the store is busy, the answer says so and the agent sees it; the call is not repeated.
- **Personal data.** Names, emails, phones, notes, tags and the search words are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool, so an agent plays with no key and no store.

Not in this package: refunds, order edits and cancels, fulfilments, inventory, draft orders and orders older than 60 days.
