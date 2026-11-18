# @baori/connector-mollie

The Mollie connector for Baori. It is data: the `baori` block of package.json declares the host, the key, the token scopes, the unsigned payment notices and its five tools; openapi.json describes the five API v2 calls; fake.js answers every tool on fakes, so Play needs no key. It holds no call code and never reads a key.

Vendor facts were read on Mollie's own pages on 17 November 2026.

## Path

The HTTP executor on the Mollie API v2 at `https://api.mollie.com/v2`, with an API key (`test_` or `live_`) or an advanced access token sent as a Bearer token ([authentication](https://docs.mollie.com/reference/authentication)).

Mollie publishes an official MCP server at `https://mcp.mollie.com/mcp` ([Mollie MCP server](https://docs.mollie.com/docs/mollie-mcp-server)), but a key cannot reach it: a person signs in on Mollie's own login screen through OAuth, and Mollie says the earlier static-token method is deprecated. Its tools also reach wider than these scopes (payments, subscriptions, mandates, balances, settlements, webhooks), and it does not issue refunds. So the package takes the REST API, whose token permissions it can name.

## Install

It is a workspace of this repository and private for now. A project lists it in its `dependencies`, and installing at the root links it:

```sh
npm install
```

Then name a connection of driver `mollie` with the key read from the environment:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  mollie: { driver: 'mollie', key: env('MOLLIE_API_KEY') },
})
```

An API key reaches every payment action of its one website profile, and is test or live by its prefix. An advanced access token reaches only the permissions chosen when it is made, so make one with the four scopes below for the narrowest reach. With such a token, a list names its `profileId` and a test call sets `testmode: true`; an API key leaves both out.

## Tools

| Tool            | Access | Scope            | What it does                                                                             |
| --------------- | ------ | ---------------- | ---------------------------------------------------------------------------------------- |
| `get-payment`   | read   | `payments.read`  | Reads one payment by its id: status, amounts, refunded and remaining amounts, and dates. |
| `list-payments` | read   | `payments.read`  | Lists payments newest first, fifty a page at most, from a payment id onwards.            |
| `list-refunds`  | read   | `refunds.read`   | Lists the refunds of one payment.                                                        |
| `create-refund` | write  | `refunds.write`  | Refunds a payment in whole or in part, for an amount it always states.                   |
| `get-customer`  | read   | `customers.read` | Reads one customer by their id: name, email and locale.                                  |

Every id is its Mollie prefix and a plain word (`tr_`, `cst_`, `pfl_`), so no path can be widened.

## Money

`create-refund` follows the Stripe connector's money rule. It declares that Mollie accepts an idempotency key in the `Idempotency-Key` header ([API idempotency](https://docs.mollie.com/reference/api-idempotency)), so the guard sends the step's operation id as the key, and a retry of the same step can never refund twice: Mollie answers a repeat of the key within one hour with the first answer, marked `Idempotent-Replayed: true`, a repeat while the first is still in progress with `409 Conflict`, and a repeat with other parameters with `400`. A refund whose answer is lost is asked once more with the same key and body, and otherwise parks with its outcome unknown. Mollie names partial refunds as a case where a retry without a key could pay twice.

The refund takes only `amount` (`currency` and a `value` with two decimals), `description` and `testmode`. It never takes `metadata`, `reverseRouting` or `routingReversals`, which move money between connected accounts. The amount is always stated, so a refund never defaults to the whole payment.

There is no payment link tool. Creating one needs the `payment-links.write` permission, outside these scopes, and makes a link a customer pays.

## Rate limits

Mollie limits each merchant in requests per second, with separate read and write buckets ([rate limiting](https://docs.mollie.com/reference/rate-limiting)). Over the limit it answers `429 Too Many Requests` with `Retry-After` in whole seconds, and every answer carries `RateLimit-Policy` and `RateLimit` headers. The guard waits as `Retry-After` says and retries a read a bounded number of times; a refund is retried only with its same idempotency key.

## Webhooks

Mollie's classic webhook signs nothing: it POSTs one form field, `id=tr_...`, as `application/x-www-form-urlencoded`, and the receiver fetches the payment to learn its status ([webhooks](https://docs.mollie.com/reference/webhooks)). The package names the guard's `hint` scheme: the guard reads only `id` from the form, refuses a notice without exactly one, and starts the run with `{"id": "tr_..."}` and nothing else. A live guard first reads the payment with `get-payment` and keys the repeat on the id and the state the package declares in `state`: `status`, `amountRefunded.value` and `amountChargedBack.value`. A notice for a state already seen starts no run, so a forged notice cannot use up the record of the payment's later change. A read that fails keeps nothing and answers `503`, so Mollie sends the notice again. Notices are counted per connection before any read, 60 a minute unless the route sets its own `.rateLimit(...)`. A guard on fakes reaches no Mollie, so it keys a notice on its id alone. `get-payment`, the `fetch` tool, takes that input as it is and reads the payment before any step trusts it. Set the route's address as the `webhookUrl` of the payments a project creates.

```ts
entry.webhook('mollie', PaymentFollowUp).signedWith('mollie')
```

Mollie calls the webhook again when a refund or chargeback changes the same payment. The refunded and charged back amounts are part of the repeat key, so each such change starts its own run. Mollie retries a failed delivery ten times over 26 hours.

Mollie's next-gen webhooks are signed: `X-Mollie-Signature: sha256=<hex>`, the HMAC-SHA256 of the raw body with no timestamp ([next-gen webhooks](https://docs.mollie.com/reference/webhooks-new)). The package does not use them yet: Mollie's webhooks page calls them beta, refund events are in its beta list, and Mollie recommends the classic webhook for payment updates until those events reach next-gen.

## Untrusted text

Every answer is Mollie's or the customer's own text and is untrusted: a payment description, a refund description, metadata or a customer name that holds instructions can neither add a tool nor start a write.

## Unconfirmed

- Whether Mollie treats a `202 Accepted` from the guard as a delivered classic webhook; its page asks for `200 OK`.
- The exact rate in each bucket, which Mollie sets per merchant and does not publish.
- Whether a classic webhook ever carries any field other than `id`.

## Check it

```sh
npm test --workspace packages/connector-mollie
```

## Docs

See [Connectors](../../docs/instructions/connectors/README.md) and [Writing a connector](../../docs/instructions/connectors/authoring.md).

## Registering the webhook

The guard does not register this webhook. Mollie takes the webhook address on each request: pass this URL as webhookUrl when a payment is created. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
