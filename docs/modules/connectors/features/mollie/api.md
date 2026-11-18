# Mollie: the API

Driver `mollie` from `@baori/connector-mollie`, on the Mollie API v2 at `https://api.mollie.com/v2`. Setting: `key` through `env('MOLLIE_API_KEY')`, an API key or an advanced access token, sent as `Authorization: Bearer <key>`.

| Tool            | Access | Scope            | Call                                 | Input                                                                                                                      |
| --------------- | ------ | ---------------- | ------------------------------------ | -------------------------------------------------------------------------------------------------------------------------- |
| `get-payment`   | read   | `payments.read`  | `GET /payments/{id}`                 | `id` (`tr_` and a plain word), `testmode`                                                                                  |
| `list-payments` | read   | `payments.read`  | `GET /payments`                      | `from` (`tr_...`), `limit` (1 to 50), `sort` (`asc` or `desc`), `profileId` (`pfl_...`), `testmode`                        |
| `list-refunds`  | read   | `refunds.read`   | `GET /payments/{paymentId}/refunds`  | `paymentId` (`tr_...`), `testmode`                                                                                         |
| `create-refund` | write  | `refunds.write`  | `POST /payments/{paymentId}/refunds` | `paymentId`, `amount` with `currency` (three capitals) and `value` (two decimals), `description` (at most 255), `testmode` |
| `get-customer`  | read   | `customers.read` | `GET /customers/{id}`                | `id` (`cst_` and a plain word), `testmode`                                                                                 |

`profileId` and `testmode` are for an advanced access token; an API key leaves them out. Each answer is Mollie's `application/hal+json`. A list answers `{count, _embedded: {payments | refunds: [...]}, _links: {next, previous}}`. `create-refund` answers HTTP 201 with the refund and sends the step's operation id as `Idempotency-Key`.

A webhook entry `entry.webhook('<source>', Agent).signedWith('mollie')` takes Mollie's unsigned classic webhook under the `hint` scheme: the form body `id=tr_...` gives the run `{"id": "tr_..."}` and nothing else, and `get-payment` is the fetch tool. A live guard reads the payment before it claims a repeat record and keys the repeat on the id, `status`, `amountRefunded.value` and `amountChargedBack.value`; a failed read answers `503` and keeps nothing. See [webhooks](../../../../instructions/webhooks/README.md).
