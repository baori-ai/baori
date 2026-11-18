# Email: api

Driver `email` from `@baori/connector-email`, transport `mail`. Settings: `smtp` and `imap`, each `{ host, port, tls }` with `tls` `implicit` or `starttls`; `username` and `password` through `env()`, or `signIn: 'gmail'` or `signIn: 'microsoft365'` with `clientId` and `clientSecret` through `env()` for the hosted per-person sign-in over XOAUTH2, which fixes `smtp` and `imap` to the provider's servers; `from`, the one plain sender address. A connection may add `live.ports`, which must include both mail ports.

| Tool          | Access | Input                                                                                    |
| ------------- | ------ | ---------------------------------------------------------------------------------------- |
| `send-mail`   | write  | `to` (list), `cc` (list), `subject`, `body`; `from` is fixed by the build to the setting |
| `search-mail` | read   | `from`, `subject`, `since` and `before` (dates), `limit` (1 to 50, default 10)           |
| `read-mail`   | read   | `id`, the UID search-mail gave                                                           |

`send-mail` answers `{id, from, to, subject, sentAt}`; `search-mail` answers `{messages: [{id, from, subject, date}]}`; `read-mail` answers the headers, `text` and `truncated`. No webhook.
