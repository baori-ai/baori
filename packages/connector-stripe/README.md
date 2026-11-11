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

## Check it

```sh
npm test --workspace packages/connector-stripe
```

It runs the Baori connector suite on this folder, then checks the tool set and the fake.

## Docs

See [Connectors](../../docs/instructions/connectors/README.md) and [Writing a connector](../../docs/instructions/connectors/authoring.md).
