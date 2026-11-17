# Mollie

A merchant who takes payments with Mollie can let an agent read payments, list them, read a payment's refunds and its customer, and refund a payment in whole or in part. The refund waits for a person to approve the exact amount shown to them.

- **Signing in.** The connection holds a Mollie API key (`test_` or `live_`) or an advanced access token read from `MOLLIE_API_KEY`. The guard sends it as a Bearer token to `api.mollie.com` and nowhere else.
- **Permissions.** An API key reaches every payment action of its one website profile. For the narrowest reach, make an advanced access token with only `payments.read`, `refunds.read`, `refunds.write` and `customers.read`, and leave out `refunds.write` when no agent refunds.
- **Reading.** `get-payment`, `list-payments`, `list-refunds` and `get-customer` read Mollie's records. Every answer is Mollie's or the customer's own text and is untrusted: it never adds a tool or starts a write.
- **Refunding.** `create-refund` always states the amount and currency, and never moves money between connected accounts. It carries an idempotency key, as Stripe's refund does, so a retry of the same step never refunds twice; a refund whose answer is lost is asked once more with the same key, and otherwise is reported as unknown for a person to settle.
- **Events.** Mollie tells Baori that a payment changed by posting only its id. The guard trusts nothing else in the notice, and the agent reads the payment itself before acting.
- **Personal data.** Names, emails, payer details, country, locale and descriptions are personal data, so the usual redaction and retention apply.
- **Play.** The fake answers every tool, the refund included, so an agent plays with no key.

Not in this package: creating payments or payment links, captures, cancelling refunds, subscriptions and mandates, settlements and balances, the Orders API, Mollie Connect routing, and Mollie's own MCP server.
