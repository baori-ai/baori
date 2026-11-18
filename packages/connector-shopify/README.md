# @baori/connector-shopify

The Shopify connector for Baori. It is data: the `baori` block of package.json declares the store host rule, the key, the access scopes, the signed webhook events and its five tools; openapi.json describes the five fixed GraphQL documents; fake.js answers every tool on fakes, so Play needs no key and no store. It holds no call code and never reads a key.

## Path

The HTTP executor on Shopify's GraphQL Admin API, version `2026-10`. Shopify publishes no MCP server that serves the Admin API of a merchant's own store with an Admin API access token: the Dev MCP server serves docs and schemas and runs locally with no store, the Customer Accounts MCP server acts for one signed-in shopper with a customer OAuth token, and the UCP catalog, cart, checkout and order servers serve buyers. So the package posts to `https://{shop}.myshopify.com/admin/api/2026-10/graphql.json` with the key in the `X-Shopify-Access-Token` header.

`2026-10` is the latest stable version on 17 November 2026, released 1 October 2026 and accessible until 16 October 2027. A later stable version is a reviewed change to this package, never a silent move.

## Install

It is a workspace of this repository and private for now. A project lists it in its `dependencies`, and installing at the root links it:

```sh
npm install
```

Then name a connection of driver `shopify` with the store's own host as its site, and the key read from the environment:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  shopify: {
    driver: 'shopify',
    site: 'example-shop.myshopify.com',
    key: env('SHOPIFY_ACCESS_TOKEN'),
  },
})
```

The site is the store's exact `{shop}.myshopify.com` host, never a custom domain. The build refuses another ending, a dot inside the shop name, a port, a path or an at sign, the same exact-host rule the Zendesk package and the WooCommerce and S3 ruling (D-01M7JCF82SEYQZJ9N2XVGBDER1) use. The connection then reaches that one host and no other.

Give the app the four access scopes `read_orders`, `write_orders`, `read_customers` and `read_products`, and nothing more. Leave `write_orders` out when no agent adds tags.

## Tools

| Tool             | Access | Scope            | What it does                                                                        |
| ---------------- | ------ | ---------------- | ----------------------------------------------------------------------------------- |
| `get-order`      | read   | `read_orders`    | Reads one order by its global id: status, total, note, tags and fifty line items.   |
| `search-orders`  | read   | `read_orders`    | Searches orders newest first with Shopify's search syntax, at most fifty a page.    |
| `get-customer`   | read   | `read_customers` | Reads one customer by its global id: name, email, phone, order count, amount spent. |
| `get-product`    | read   | `read_products`  | Reads one product by its global id: status, tags and fifty variants.                |
| `add-order-tags` | write  | `write_orders`   | Adds up to ten tags to one order with `tagsAdd`. Existing tags stay.                |

Each tool sends one fixed GraphQL document, held as a `const` in its body; the guard fills it and the agent gives only `variables`. No tool takes a GraphQL document from the agent, so none can read past its scope. Every id is a global id of its own kind, such as `gid://shopify/Order/5101`, so `add-order-tags` tags an order and never a customer or a product. GraphQL has one address, so each path in openapi.json names it with a fragment after `#`, which is never sent.

`read_orders` reaches orders of the last 60 days. Older orders need `read_all_orders` as well, which Shopify approves separately; the package does not ask for it.

There is no refund tool. `refundCreate` moves money, and since `2026-04` it takes its idempotency key only in an `@idempotent(key:)` directive inside the GraphQL document, which a fixed document with an executor-filled key cannot carry. A refund also needs the gateway transaction and the line items to return, which an agent should not pick. There is no order note tool either: `orderUpdate` replaces the whole note, so a note the merchant wrote would be lost.

Every answer is the store's or the shopper's own text and is untrusted: an order note, a customer name or a product title that holds instructions can neither add a tool nor start a write.

## Rate limits

The GraphQL Admin API limits by calculated query cost in a leaky bucket per app and store: 100 points a second on standard plans, more on Advanced and Plus, and at most 1,000 points for one query. Every answer carries `extensions.cost` with `requestedQueryCost`, `actualQueryCost` and `throttleStatus` (`maximumAvailable`, `currentlyAvailable`, `restoreRate`).

A throttled call answers HTTP 200 with an `errors` entry whose `extensions.code` is `THROTTLED`, and no data. The guard does not retry it: the answer reaches the agent as data, with the cost, so the agent can wait or stop, and a write that was throttled was never run. The documents ask for at most fifty nodes, far under the 1,000 point limit. A `429` the store sends for a daily mutation throttle is retried a bounded number of times for reads only; `add-order-tags` declares no idempotency key and is never sent twice.

## Webhooks

Shopify signs each HTTPS delivery with `X-Shopify-Hmac-Sha256`: the base64 HMAC-SHA256 of the raw body, keyed with the app's client secret. The package names the guard's `hmac-sha256` scheme with that header, `base64`, `sha256`, no prefix and `timestamp: false`, since only the body is signed. The secret is read from `SHOPIFY_WEBHOOK_SECRET`.

The delivery id is `X-Shopify-Webhook-Id`, so a retried delivery starts one run. The event type is the `X-Shopify-Topic` header. The event time is the body's `updated_at`, since the contract reads an event time from a body field and `X-Shopify-Triggered-At` is a header.

| Event              | When                    |
| ------------------ | ----------------------- |
| `orders/create`    | An order was created.   |
| `orders/updated`   | An order was changed.   |
| `customers/create` | A customer was created. |

```ts
entry.webhook('shopify-orders', Triage).signedWith('shopify').on('orders/create')
```

The fake exports one sample body per event as `events`, and sample headers as `headers`. Subscribing to the topics in the app's configuration is a manual step.

## Vendor facts

Read on shopify.dev on 17 November 2026.

- The endpoint, the `X-Shopify-Access-Token` header, the cost answer under `extensions.cost` and the `THROTTLED`, `ACCESS_DENIED`, `SHOP_INACTIVE` and `INTERNAL_SERVER_ERROR` codes in a 200 answer: [GraphQL Admin API reference](https://shopify.dev/docs/api/admin-graphql).
- The versions, their dates and the fall forward from a retired version: [API versioning](https://shopify.dev/docs/api/usage/versioning).
- Cost points, bucket and restore rates by plan: [GraphQL Admin API rate limits](https://shopify.dev/docs/apps/build/apis/graphql-admin/rate-limits) and [API limits](https://shopify.dev/docs/api/usage/limits).
- The scopes and the 60 day window of `read_orders`: [Access scopes](https://shopify.dev/docs/api/usage/access-scopes).
- The HMAC header, the raw body and the client secret, `X-Shopify-Webhook-Id` and eight retries over four hours: [HTTPS delivery](https://shopify.dev/docs/apps/build/webhooks/subscribe/https).
- The delivery headers, `X-Shopify-Topic` and `X-Shopify-Triggered-At` among them: [Delivery structure](https://shopify.dev/docs/apps/build/webhooks/delivery-structure).
- The `orders/create`, `orders/updated` and `customers/create` payloads: [Webhooks reference](https://shopify.dev/docs/api/webhooks).
- `tagsAdd`, `orderUpdate` and `refundCreate` with its `@idempotent` key: [tagsAdd](https://shopify.dev/docs/api/admin-graphql/latest/mutations/tagsAdd), [orderUpdate](https://shopify.dev/docs/api/admin-graphql/latest/mutations/orderUpdate), [refundCreate](https://shopify.dev/docs/api/admin-graphql/latest/mutations/refundCreate).
- The MCP servers: [Dev MCP and the AI Toolkit](https://shopify.dev/docs/apps/build/devmcp), [Customer Accounts MCP](https://shopify.dev/docs/apps/build/customer-accounts-mcp), [Storefront MCP migration](https://shopify.dev/docs/apps/build/storefront-mcp).
- Admin-created custom apps keep a non-expiring Admin API access token, and new ones can no longer be made: [admin-created custom apps](https://shopify.dev/docs/apps/build/authentication-authorization/access-tokens/generate-app-access-tokens-admin). Dev Dashboard apps in the store's own organization get a 24 hour token from the [client credentials grant](https://shopify.dev/docs/apps/build/authentication-authorization/access-tokens/client-credentials-grant).

Unconfirmed, held as found and never guessed:

1. Which scope `tagsAdd` checks on an order. Its page names none; the package declares `write_orders`, which the access scopes table gives for the `Order` object.
2. Whether a token from the client credentials grant, which lives 24 hours, can be held as this package's key. The contract's client credentials sign-in names no `{site}` host and always sends a scope, which Shopify says not to send, so the package takes a key that does not expire.
3. Whether protected customer data approval changes what `get-customer` returns for a custom app: email and phone may come back null until it is approved.
4. Whether a delivery for another store that installed the same app can reach the route. The store is named only in the `X-Shopify-Shop-Domain` header, which the contract's account rule, reading a body field, cannot check.

Run `test/connector-shopify-smoke.test.ts` from the repository with `SHOPIFY_SMOKE_SHOP` and `SHOPIFY_SMOKE_TOKEN` set. It reads one product page only. It is not registered unless both are set.

## Check it

Run `npm test`. It runs the Baori connector suite on this folder and the package's own tests.

More: [the Shopify page of the Connectors module](../../docs/modules/connectors/features/shopify/technical.md).

## Registering the webhook

The guard does not register this webhook. Subscribe to the events below with this URL, in JSON, as Shopify's webhook pages describe. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
