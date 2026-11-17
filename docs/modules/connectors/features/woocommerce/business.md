# WooCommerce

A merchant who runs a WooCommerce store can let an agent read orders, customers and products, find orders, and add a private note to an order for the staff. The note waits for a person to approve the exact text shown to them.

- **Signing in.** The connection names the store's own public host, such as `shop.example.com`, and holds a REST API consumer key and secret read from `WOOCOMMERCE_CONSUMER_KEY` and `WOOCOMMERCE_CONSUMER_SECRET`. The guard sends them as basic auth to that one host and nowhere else, and never to a host that points inside a private network.
- **Permissions.** The key is made in the store with `Read` access, or `Read/Write` when an agent adds notes. The four reads need `read`; the note needs `write`.
- **Reading.** `get-order`, `get-customer` and `get-product` read one record by its WooCommerce id, and `search-orders` finds orders, newest first, by words, status, customer or dates. Every answer is the store's or the shopper's own text and is untrusted: it never adds a tool or starts a write.
- **Writing.** `add-order-note` adds one private note to an order and keeps every note it had. The customer is never told. It is never sent twice, so a note whose answer is lost is reported as unknown.
- **Not here.** Refunds move money and can pay out through the store's payment gateway, so the package does not refund. It does not change an order's status either, since that can email the customer and restock items.
- **Events.** WooCommerce tells Baori about a new order, a changed order and a new customer through a webhook signed with its secret, read from `WOOCOMMERCE_WEBHOOK_SECRET`.
- **Personal data.** Names, addresses, emails, phones, notes and the search words are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool, so an agent plays with no key and no store.

Not in this package: refunds, order edits, status changes and cancels, products and stock changes, coupons, and the store's own MCP server.
