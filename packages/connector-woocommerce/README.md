# @baori/connector-woocommerce

The WooCommerce connector for Baori. It is data: the `baori` block of package.json declares the store host rule, the key, the key permissions, the signed webhook events and its five tools; openapi.json describes the five REST calls; fake.js answers every tool on fakes, so Play needs no key and no store. It holds no call code and never reads a key.

## Path

The HTTP executor on the WooCommerce REST API v3 at `https://{store}/wp-json/wc/v3`, with the consumer key and consumer secret as HTTP basic auth over HTTPS.

WooCommerce's MCP support is served by each store itself and is not a server a key can reach. The WooCommerce MCP beta of 10.3 ran at `/wp-json/woocommerce/mcp` with a REST API key in `X-MCP-API-Key`; it was deprecated in 10.9, and WooCommerce 11.3 removes it: that endpoint answers HTTP 410. From 11.3 an MCP client needs the separate WordPress MCP Adapter plugin installed on the store, connects to `/wp-json/mcp/mcp-adapter-default-server`, and signs in with a WordPress user name and application password, not a WooCommerce key. That default server exposes every public ability every plugin on the site registers, so its tool list depends on the store's plugins and versions and reaches wider than an order, customer and product scope. So the package takes the REST API, which every store with pretty permalinks serves, and whose key permission it can name.

## Install

It is a workspace of this repository and private for now. A project lists it in its `dependencies`, and installing at the root links it:

```sh
npm install
```

Then name a connection of driver `woocommerce` with the store's own host as its site, and the key and secret read from the environment:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  woocommerce: {
    driver: 'woocommerce',
    site: 'shop.example.com',
    key: env('WOOCOMMERCE_CONSUMER_KEY'),
    secret: env('WOOCOMMERCE_CONSUMER_SECRET'),
  },
})
```

WooCommerce runs on each merchant's own server, so its host has no fixed ending. The connection names the store's whole public host, as the WooCommerce and S3 ruling (D-01M7JCF82SEYQZJ9N2XVGBDER1) says. The build refuses a scheme, a path, a port, an at sign, an address by number and a local name such as `localhost`, `.local` or `.internal`. The connection then reaches that one host, and the fence refuses it when it resolves to a private, loopback or link-local address, so a store host can never point the guard inside a network.

Make the key under WooCommerce > Settings > Advanced > REST API, for a user with only the rights the agents need. Give it `Read` access, or `Read/Write` (`read_write`) when an agent adds order notes. The package's two scopes are these permissions: `read` for the four reads, `write` for the note.

## Tools

| Tool             | Access | Scope   | What it does                                                                                 |
| ---------------- | ------ | ------- | -------------------------------------------------------------------------------------------- |
| `get-order`      | read   | `read`  | Reads one order by its id: status, totals, billing and shipping addresses and line items.    |
| `search-orders`  | read   | `read`  | Lists orders newest first by search text, status, customer or date range, fifty a page most. |
| `get-customer`   | read   | `read`  | Reads one customer by their id: email, names, user name and addresses.                       |
| `get-product`    | read   | `read`  | Reads one product by its id: price, stock and categories.                                    |
| `add-order-note` | write  | `write` | Adds one private note to an order. It adds a note and replaces none.                         |

Every id is a whole number, so no path can be widened. `add-order-note` takes only the note's text: `customer_note` is never sent, so the note stays private to the store's staff and WooCommerce never emails the customer about it. The note is attributed to the system, not to the key's user. A search never lists trashed orders.

There is no refund tool. A refund moves money, and `POST /orders/<id>/refunds` can also send the money back through the payment gateway, which an agent should not decide. There is no order status tool either: a status change can email the customer and can restock items, which is more than a note.

Every answer is the store's or the shopper's own text and is untrusted: a customer note, a name or a product description that holds instructions can neither add a tool nor start a write.

## Rate limits

The REST API v3 pages publish no rate limit for authenticated calls. Lists are paged: ten a page by default, `per_page` to change it, and the `X-WP-Total` and `X-WP-TotalPages` headers count the results. The package caps `per_page` at fifty. A `429` or `503` from the store's host is retried a bounded number of times for reads only; `add-order-note` declares no idempotency key and is never sent twice.

## Webhooks

WooCommerce signs each delivery with `X-WC-Webhook-Signature`: the base64 HMAC-SHA256 of the raw body, keyed with the webhook's secret. The package names the guard's `hmac-sha256` scheme with that header, `base64`, `sha256`, no prefix and `timestamp: false`, since only the body is signed. The secret is read from `WOOCOMMERCE_WEBHOOK_SECRET`.

The delivery id and the event id are the resource's `id`, the `X-WC-Webhook-Topic` header and `date_modified_gmt`, joined by colons, such as `727:order.updated:2026-11-17T09:00:00`. A topic whose body has no `date_modified_gmt` falls back to the id and the topic, so two deletes of one order within the repeat window count once. Two different orders in the same second start two runs, a byte-identical resend starts none, and two edits of one order in the same second collapse into one run, since WooCommerce's modified time counts whole seconds. `X-WC-Webhook-Delivery-ID`, made from the webhook id and the current second, is no longer read. The event type is the `X-WC-Webhook-Topic` header, such as `order.created`. Each delivery also carries `X-WC-Webhook-Resource`, `X-WC-Webhook-Event`, `X-WC-Webhook-ID` and `X-WC-Webhook-Source`. The package names no event time: WooCommerce's times carry no zone, so the time the delivery came is used.

| Event              | When                    |
| ------------------ | ----------------------- |
| `order.created`    | An order was created.   |
| `order.updated`    | An order was changed.   |
| `customer.created` | A customer was created. |

```ts
entry.webhook('woocommerce-orders', Triage).signedWith('woocommerce').on('order.created')
```

The fake exports one sample body per event as `events`, and sample headers as `headers`. Making the webhooks under WooCommerce > Settings > Advanced > Webhooks, with the route's address and the secret, is a manual step. A webhook is disabled after five failed deliveries in a row.

## Vendor facts

Read on 17 November 2026.

- REST API v3 at `/wp-json/wc/v3`, basic auth with the consumer key as the user name and the consumer secret as the password, key permissions `read`, `write` and `read_write`, paging and `X-WP-Total`, the order, customer, product and order note calls, and the webhook headers, topics and five failure rule: [WooCommerce REST API docs](https://woocommerce.github.io/woocommerce-rest-api-docs/).
- A `read` key may use GET and HEAD, a `write` key POST, PUT, PATCH and DELETE, `read_write` both: [`check_permissions` in the REST authentication class](https://github.com/woocommerce/woocommerce/blob/trunk/plugins/woocommerce/includes/class-wc-rest-authentication.php).
- Creating an order note answers HTTP 201: [the order notes controller](https://github.com/woocommerce/woocommerce/blob/trunk/plugins/woocommerce/includes/rest-api/Controllers/Version1/class-wc-rest-order-notes-v1-controller.php).
- The signature is computed over the body after it is encoded, and the delivery id is a hash of the webhook id and the current second: [the webhook class](https://github.com/woocommerce/woocommerce/blob/trunk/plugins/woocommerce/includes/class-wc-webhook.php).
- The MCP beta and its REST API key: [Call for Testing: WooCommerce MCP Beta](https://developer.woocommerce.com/2025/11/03/call-for-testing-woocommerce-mcp-beta/). The canonical abilities of 10.9: [canonical WooCommerce abilities](https://developer.woocommerce.com/2026/05/12/mcp-abilities-api-10-9/). The removal of the WooCommerce MCP endpoint in 11.3 and the move to the MCP Adapter with an application password: [WooCommerce 11.3 MCP Adaptor updates](https://developer.woocommerce.com/2026/10/21/woocommerce-11-3-mcp/).

Unconfirmed, held as found and never guessed:

1. A rate limit for authenticated REST API v3 calls. None is published; a store's host may add its own.
2. Which topics carry no `date_modified_gmt`. The package assumes a delete may not, and keys such a delivery on the id and the topic; not read on a vendor page.
3. Whether the ping WooCommerce sends when a webhook is saved, a form body `webhook_id=<id>`, carries a signature. The route refuses it either way, as it names no declared topic.
4. Whether every store host answers the basic auth header. The docs say some servers do not pass the `Authorization` header and suggest the key in the query string instead, which this package never does, since a key in a URL lands in logs.

Run `test/connector-woocommerce-smoke.test.ts` from the repository with `WOOCOMMERCE_SMOKE_STORE`, `WOOCOMMERCE_SMOKE_KEY` and `WOOCOMMERCE_SMOKE_SECRET` set. It reads one product page only. It is not registered unless all three are set.

## Check it

Run `npm test`. It runs the Baori connector suite on this folder and the package's own tests.

More: [the WooCommerce page of the Connectors module](../../docs/modules/connectors/features/woocommerce/technical.md).

## Registering the webhook

The guard does not register this webhook. WooCommerce holds one topic per webhook: add one webhook per event below with this delivery URL and the connection's signing secret as its secret. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
