# WooCommerce: the API

Driver `woocommerce` from `@baori/connector-woocommerce`, on the WooCommerce REST API v3 at `https://{store}/wp-json/wc/v3`. Settings: `site`, the store's whole public host, `key` through `env('WOOCOMMERCE_CONSUMER_KEY')` and `secret` through `env('WOOCOMMERCE_CONSUMER_SECRET')`, sent together as HTTP basic auth. The webhook secret is read from `WOOCOMMERCE_WEBHOOK_SECRET`.

| Tool             | Access | Scope   | Call                      | Input                                                                                                                            |
| ---------------- | ------ | ------- | ------------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `get-order`      | read   | `read`  | `GET /orders/{id}`        | `id`, a whole number                                                                                                             |
| `search-orders`  | read   | `read`  | `GET /orders`             | `search` (at most 200 characters), `status`, `customer`, `after`, `before` (`YYYY-MM-DDTHH:MM:SS`), `page`, `per_page` (1 to 50) |
| `get-customer`   | read   | `read`  | `GET /customers/{id}`     | `id`, a whole number                                                                                                             |
| `get-product`    | read   | `read`  | `GET /products/{id}`      | `id`, a whole number                                                                                                             |
| `add-order-note` | write  | `write` | `POST /orders/{id}/notes` | `id`, a whole number, and `note` (1 to 2000 characters); `customer_note` is never sent                                           |

Each answer is the store's JSON as REST API v3 sends it. A list counts its results in `X-WP-Total` and `X-WP-TotalPages`. `add-order-note` answers HTTP 201 with the note.

A webhook entry `entry.webhook('<source>', Agent).signedWith('woocommerce').on('order.created')` checks `X-WC-Webhook-Signature` as the base64 HMAC-SHA256 of the raw body under the `hmac-sha256` scheme with no timestamp; the resource `id`, the topic and `date_modified_gmt` make the delivery id and `X-WC-Webhook-Topic` is the event type, one of `order.created`, `order.updated` and `customer.created`. See [webhooks](../../../../instructions/webhooks/README.md).
