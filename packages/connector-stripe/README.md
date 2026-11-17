# @baori/connector-stripe

The Stripe connector for Baori. It is data and holds no call code: the `baori` block of its `package.json` declares the host, the env key name and each tool; `openapi.json` describes the four operations; `fake.js` answers every tool on fakes. It never reads a key.

For now its tools play on fakes only. Real calls to Stripe come in the next change, made by the guard.

- The one host it may reach: `api.stripe.com`.
- The env key it names: `STRIPE_API_KEY`. The package holds the name and never a value.
- The Stripe API version its schemas and its fake were written against: `2024-06-20`.
- Bodies are form-encoded, as Stripe expects.
- Every field of every tool has a data class in the `fields` of its tool.

## Tools

| Tool                             | Access | What it does                                               |
| -------------------------------- | ------ | ---------------------------------------------------------- |
| `stripe/retrieve-customer`       | read   | Reads one customer by its id.                              |
| `stripe/retrieve-charge`         | read   | Reads one charge by its id.                                |
| `stripe/retrieve-payment-intent` | read   | Reads one payment intent by its id.                        |
| `stripe/create-refund`           | write  | Refunds a charge or a payment intent, in whole or in part. |

The names above are for a connection called `stripe`. A tool is always granted as `<connection>/<tool>`.

`create-refund` declares that Stripe accepts an idempotency key in the `Idempotency-Key` header, so a retry of the same step can never refund twice.

## Install

The package is private to this repository for now. A project lists it in its dependencies, and installing at the root links it:

```sh
npm install
```

## Example

Add the connection in `config/connections.ts`, with the key read from the environment:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  stripe: { driver: 'stripe', key: env('STRIPE_API_KEY') },
})
```

Grant the connection and the tool in the agent's `agent.yaml`:

```yaml
connections: [stripe:read]

tools:
  stripe/retrieve-charge: read
```

Then call it from the agent's flow:

```ts
override flow(): AgentFlow {
  return this.step(tool('stripe/retrieve-charge'))
}
```

On fakes the answer comes from `fake.js`, with no key and no network.

## Webhooks

Stripe signs each event it sends. This package declares the stripe signing scheme, the env key `STRIPE_WEBHOOK_SECRET` and the delivery id field `id`, so a project can route events in with no check code:

```ts
entry.webhook('stripe', Agent).signedWith('stripe')
```

The guard checks the Stripe-Signature header over the raw body and a five minute timestamp window before anything runs, and a retry with the same `id` answers the run it first started. Set `STRIPE_WEBHOOK_SECRET` in `.env` or the environment; `baori doctor` shows the connection grey until it is set. See [Webhooks](../../docs/instructions/webhooks/README.md).

## Events

The package declares the events Stripe sends, so an agent subscribes to one by name and gets one run per event:

```ts
entry.webhook('stripe', Billing).signedWith('stripe').on('invoice.payment_failed')
```

| Event                           | What happened                     |
| ------------------------------- | --------------------------------- |
| `checkout.session.completed`    | A Checkout session was completed. |
| `payment_intent.succeeded`      | A payment intent succeeded.       |
| `invoice.paid`                  | An invoice was paid.              |
| `invoice.payment_failed`        | A payment of an invoice failed.   |
| `charge.refunded`               | A charge was refunded.            |
| `customer.subscription.deleted` | A subscription ended.             |

The type is read from `type`, the event's own id from `id` and when it happened from `created` in seconds. Each event starts a run with `{ event, occurredAt }`, and a resent event starts none. The fake exports a sample of each event under `events`.

## Check it

```sh
npm test --workspace packages/connector-stripe
```

It runs the Baori connector suite on this folder, then checks the tool set and the fake.

## Docs

See [Connectors](../../docs/instructions/connectors/README.md) and [Writing a connector](../../docs/instructions/connectors/authoring.md).

## Registering the webhook

`baori connect <connection> --console <the guard's public address>` registers the webhook through this API with the connection's own key, behind the fence: it lists the endpoints, updates the one at the address or at an old address of the same route, or creates one, so running it twice registers once. The signing secret Stripe returns on creating is kept in `.env` as `STRIPE_WEBHOOK_SECRET`, and a value it held moves to `STRIPE_WEBHOOK_SECRET_PREVIOUS`. `baori doctor --console <address>` shows whether it is registered, an event missing or an old address, and a refusal names the permission it needs. A failed or refused registration saves nothing and prints the address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
