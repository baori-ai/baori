# WhatsApp: the API

Driver `whatsapp` from `@baori/connector-whatsapp`, on the WhatsApp Cloud API, Graph API `v26.0` at `https://graph.facebook.com/v26.0`. Settings: `key` through `env('WHATSAPP_ACCESS_TOKEN')`, sent as `Authorization: Bearer <token>`, and `account`, the business phone number id in plain words. Bodies are JSON.

| Tool            | Access | Scope                         | Call                               | Input                                                                                                             |
| --------------- | ------ | ----------------------------- | ---------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `send-text`     | write  | `whatsapp_business_messaging` | `POST /{phone_number_id}/messages` | `messaging_product` `whatsapp`, `to` (digits), `type` `text`, `text.body` (1 to 4096), `text.preview_url`         |
| `send-template` | write  | `whatsapp_business_messaging` | `POST /{phone_number_id}/messages` | `to`, `type` `template`, `template.name`, `template.language.code`, header and body components of text parameters |
| `mark-read`     | write  | `whatsapp_business_messaging` | `POST /{phone_number_id}/messages` | `messaging_product` `whatsapp`, `status` `read`, `message_id` (a `wamid`)                                         |

Each tool has its own operation on the path, `#text`, `#template` or `#read`, a fragment no request sends, so Meta sees the plain `/messages` path. A tool takes only the fields in its row and refuses any other before a request. `phone_number_id` is fixed by the build to the connection's `account` and cannot be set by a caller. A send answers `{messaging_product, contacts: [{input, wa_id}], messages: [{id, message_status}]}`; a read receipt answers `{success: true}`. No idempotency key is sent.

A webhook entry `entry.webhook('<source>', Agent).signedWith('whatsapp').on('message.received')` takes Meta's signed webhooks under the `hmac-sha256` scheme with `X-Hub-Signature-256`, prefix `sha256=` and hex. Each item of `entry[].changes[].value.messages[]` and `.statuses[]` is one event carrying its `metadata` and `contacts`; its id is the `wamid`, joined with the status for a status, and `metadata.phone_number_id` must equal the connection's `account`. `GET` on the same address answers Meta's `hub.challenge` when `hub.verify_token` matches `WHATSAPP_VERIFY_TOKEN`. See [webhooks](../../../../instructions/webhooks/README.md).
