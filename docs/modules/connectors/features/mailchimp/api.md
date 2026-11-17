# Mailchimp: the API

Driver `mailchimp` from `@baori/connector-mailchimp`, on the Mailchimp Marketing API 3.0 at `https://{site}/3.0`. Settings: `site`, the account's data centre host, which must end in `.api.mailchimp.com`, and `key` through `env('MAILCHIMP_API_KEY')`, sent as `Authorization: Bearer <key>`. Bodies are JSON.

```ts
mailchimp: { driver: 'mailchimp', site: 'us21.api.mailchimp.com', key: env('MAILCHIMP_API_KEY') }
```

| Tool             | Access | Scope   | Call                                                   | Input                                                                                                                             |
| ---------------- | ------ | ------- | ------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------- |
| `get-list`       | read   | `read`  | `GET /lists/{list_id}`                                 | `list_id`                                                                                                                         |
| `get-member`     | read   | `read`  | `GET /lists/{list_id}/members/{subscriber_hash}`       | `list_id`, `subscriber_hash` (an email address or its MD5 hash)                                                                   |
| `upsert-member`  | write  | `write` | `PUT /lists/{list_id}/members/{subscriber_hash}`       | `list_id`, `subscriber_hash`, `email_address`, `status_if_new`, and optionally `status`, `merge_fields`, `language`, `email_type` |
| `tag-member`     | write  | `write` | `POST /lists/{list_id}/members/{subscriber_hash}/tags` | `list_id`, `subscriber_hash` (the 32 character hash only), `tags` (1 to 10, each `name` and `active` or `inactive`)               |
| `list-campaigns` | read   | `read`  | `GET /campaigns`                                       | `count` (1 to 100), `offset`, `status`, `type`, `list_id`, `since_send_time`, `before_send_time`, `sort_field`, `sort_dir`        |

A tool takes only the fields in its row and refuses any other before a request. A list id or member holding a slash, a question mark or a space is refused. The statuses a write may set are `subscribed`, `unsubscribed`, `pending` and `transactional`; `cleaned` is Mailchimp's own. `tag-member` answers an empty object, as Mailchimp answers 204. No idempotency key is sent; a write answered 429 or lost is never sent again, and a read answered 429 is retried.

No webhook entry is offered for Mailchimp.
