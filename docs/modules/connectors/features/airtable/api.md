# Airtable: the API

Driver `airtable` from `@baori/connector-airtable`, on the Airtable Web API at `https://api.airtable.com`. Setting: `key` through `env('AIRTABLE_TOKEN')`, a personal access token sent as `Authorization: Bearer <token>`. Bodies are JSON. `account` names the base whose pings the connection takes.

```ts
airtable: { driver: 'airtable', key: env('AIRTABLE_TOKEN'), account: 'appXXXXXXXXXXXXXX' }
```

| Tool                    | Access | Scope                | Call                                                   | Input                                                                                               |
| ----------------------- | ------ | -------------------- | ------------------------------------------------------ | --------------------------------------------------------------------------------------------------- |
| `list-records`          | read   | `data.records:read`  | `GET /v0/{baseId}/{tableIdOrName}`                     | `baseId`, `tableIdOrName`, `filterByFormula`, `view`, `pageSize` (1 to 100), `maxRecords`, `offset` |
| `get-record`            | read   | `data.records:read`  | `GET /v0/{baseId}/{tableIdOrName}/{recordId}`          | `baseId`, `tableIdOrName`, `recordId`                                                               |
| `create-records`        | write  | `data.records:write` | `POST /v0/{baseId}/{tableIdOrName}`                    | `baseId`, `tableIdOrName`, `records` (1 to 10, each `fields`), `typecast`                           |
| `update-records`        | write  | `data.records:write` | `PATCH /v0/{baseId}/{tableIdOrName}`                   | `baseId`, `tableIdOrName`, `records` (1 to 10, each `id` and `fields`), `typecast`                  |
| `list-bases`            | read   | `schema.bases:read`  | `GET /v0/meta/bases`                                   | `offset`                                                                                            |
| `get-base-schema`       | read   | `schema.bases:read`  | `GET /v0/meta/bases/{baseId}/tables`                   | `baseId`                                                                                            |
| `list-webhook-payloads` | read   | `webhook:manage`     | `GET /v0/bases/{baseId}/webhooks/{webhookId}/payloads` | `baseId`, `webhookId`, `cursor`, `limit` (1 to 50)                                                  |

A tool takes only the fields in its row and refuses any other before a request. `baseId` is `app` and 14 letters and digits, `recordId` `rec` and 14, `webhookId` `ach` and 14, and `tableIdOrName` a `tbl` id or a name of letters, digits, spaces and `_ ( ) . & ' -` starting with a letter or digit. `filterByFormula` (at most 4,000 characters) is sent only as a query value and only filters. No idempotency key is sent; a write answered 429 or lost is never sent again, and a read answered 429 is retried with bounded backoff.

A webhook entry `entry.webhook('<source>', Agent).signedWith('airtable').on('webhook.ping')` takes Airtable's pings under the `hmac-sha256` scheme read from `X-Airtable-Content-MAC` (`hmac-sha256=<hex>`, the body alone, no timestamp), keyed with the base64-decoded `macSecret` held in `AIRTABLE_WEBHOOK_MAC_SECRET` as Airtable answers it. The delivery id is `timestamp`; the account field is `base.id`. See [webhooks](../../../../instructions/webhooks/README.md).
