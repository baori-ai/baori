# Calendly: the API

Driver `calendly` from `@baori/connector-calendly`, on the Calendly API v2 at `https://api.calendly.com`. Setting: `key` through `env('CALENDLY_API_TOKEN')`, a personal access token sent as `Authorization: Bearer <token>`. Bodies are JSON.

```ts
calendly: { driver: 'calendly', key: env('CALENDLY_API_TOKEN') }
```

| Tool                     | Access | Scope                    | Call                                         | Input                                                                                                                                                                                                         |
| ------------------------ | ------ | ------------------------ | -------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `get-current-user`       | read   | `users:read`             | `GET /users/me`                              | none                                                                                                                                                                                                          |
| `list-scheduled-events`  | read   | `scheduled_events:read`  | `GET /scheduled_events`                      | `user` or `organization` (an `https://api.calendly.com/users/...` or `/organizations/...` uri), `invitee_email`, `status`, `min_start_time`, `max_start_time` (UTC), `sort`, `count` (1 to 100), `page_token` |
| `get-scheduled-event`    | read   | `scheduled_events:read`  | `GET /scheduled_events/{uuid}`               | `uuid`                                                                                                                                                                                                        |
| `list-event-invitees`    | read   | `scheduled_events:read`  | `GET /scheduled_events/{uuid}/invitees`      | `uuid`, `status`, `email`, `sort`, `count`, `page_token`                                                                                                                                                      |
| `cancel-scheduled-event` | write  | `scheduled_events:write` | `POST /scheduled_events/{uuid}/cancellation` | `uuid`, `reason` (1 to 10000 characters)                                                                                                                                                                      |
| `create-scheduling-link` | write  | `scheduling_links:write` | `POST /scheduling_links`                     | `max_event_count` (`"1"`), `owner` (an `https://api.calendly.com/event_types/...` uri), `owner_type` (`EventType`)                                                                                            |

A tool takes only the fields in its row and refuses any other before a request. An id holding a slash, a question mark or a space, or a uri on another host or of another kind, is refused. No idempotency key is sent; a write answered 429 or lost is never sent again, and a read answered 429 is retried. A second cancel of one event is answered 403 `Event is already canceled`.

A webhook entry `entry.webhook('<source>', Agent).signedWith('calendly').on('invitee.created', 'invitee.canceled')` takes Calendly's invitee events under the `stripe` scheme read from `Calendly-Webhook-Signature`, keyed with `CALENDLY_WEBHOOK_SIGNING_KEY`. The type is `event`; the delivery id is `created_at` joined with `event`. Set the same signing key when the webhook subscription is created. See [webhooks](../../../../instructions/webhooks/README.md).
