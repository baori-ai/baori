# GoHighLevel: the API

Driver `gohighlevel` from `@baori/connector-gohighlevel`, on HighLevel's API at `https://services.leadconnectorhq.com` with the header `Version: 2021-07-28`. Settings: `key` through `env('GOHIGHLEVEL_TOKEN')`, sent as a Bearer token, and `account`, the sub-account's location id. A project may set its own webhook key in `GOHIGHLEVEL_WEBHOOK_PUBLIC_KEY`; left unset, HighLevel's published key is used.

| Tool                   | Access | Scope                    | Input                                                                                                 |
| ---------------------- | ------ | ------------------------ | ----------------------------------------------------------------------------------------------------- |
| `get-contact`          | read   | `contacts.readonly`      | `contactId`                                                                                           |
| `search-contacts`      | read   | `contacts.readonly`      | `locationId`, `query` (at most 75 characters), `page` (1 to 20), `pageLimit` (1 to 500)               |
| `get-opportunity`      | read   | `opportunities.readonly` | `id`                                                                                                  |
| `search-opportunities` | read   | `opportunities.readonly` | `location_id`, `q`, `pipeline_id`, `pipeline_stage_id`, `contact_id`, `status`, `page`, `limit` (100) |
| `create-contact`       | write  | `contacts.write`         | `locationId`, names, `email`, `phone`, `companyName`, `source`, `tags`                                |
| `update-contact`       | write  | `contacts.write`         | `contactId`, names, `email`, `phone`, `companyName`, `source`; never `tags`                           |
| `create-note`          | write  | `contacts.write`         | `contactId`, `body`, `title`                                                                          |
| `add-tags`             | write  | `contacts.write`         | `contactId`, `tags` (1 to 20)                                                                         |

A webhook entry `entry.webhook('<source>', Agent).signedWith('gohighlevel').on('ContactCreate')` checks `X-GHL-Signature` as the base64 Ed25519 signature of the raw body under the `ed25519` scheme; `webhookId` is the delivery id and `locationId` must equal the connection's `account`. See [webhooks](../../../../instructions/webhooks/README.md).
