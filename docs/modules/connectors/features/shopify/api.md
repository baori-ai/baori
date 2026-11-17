# Shopify: the API

Driver `shopify` from `@baori/connector-shopify`, on Shopify's GraphQL Admin API at `https://{shop}.myshopify.com/admin/api/2026-10/graphql.json`. Settings: `site`, the store's exact `{shop}.myshopify.com` host, and `key` through `env('SHOPIFY_ACCESS_TOKEN')`, sent in the `X-Shopify-Access-Token` header. The webhook secret, the app's client secret, is read from `SHOPIFY_WEBHOOK_SECRET`.

Every tool takes `variables` only; its GraphQL document is fixed in the package and filled by the guard.

| Tool             | Access | Scope            | Variables                                                                     |
| ---------------- | ------ | ---------------- | ----------------------------------------------------------------------------- |
| `get-order`      | read   | `read_orders`    | `id`, a `gid://shopify/Order/<n>`                                             |
| `search-orders`  | read   | `read_orders`    | `search` (at most 200 characters), `first` (1 to 50), `after` (a page cursor) |
| `get-customer`   | read   | `read_customers` | `id`, a `gid://shopify/Customer/<n>`                                          |
| `get-product`    | read   | `read_products`  | `id`, a `gid://shopify/Product/<n>`                                           |
| `add-order-tags` | write  | `write_orders`   | `id`, a `gid://shopify/Order/<n>`, and `tags` (1 to 10, no comma in a tag)    |

Each answer is GraphQL's `{ data, errors, extensions }`. A throttled call answers `errors[].extensions.code` `THROTTLED` with `extensions.cost.throttleStatus`, and is returned as data, not retried.

A webhook entry `entry.webhook('<source>', Agent).signedWith('shopify').on('orders/create')` checks `X-Shopify-Hmac-Sha256` as the base64 HMAC-SHA256 of the raw body under the `hmac-sha256` scheme with no timestamp; `X-Shopify-Webhook-Id` is the delivery id and `X-Shopify-Topic` the event type, one of `orders/create`, `orders/updated` and `customers/create`. See [webhooks](../../../../instructions/webhooks/README.md).
