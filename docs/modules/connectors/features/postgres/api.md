# Postgres: api

Driver `postgres` from `@baori/connector-postgres`, transport `postgres`. A postgres connection that declares `statements` is the connector connection; one without stays the store's connection. Settings: `url` through `env()`; `host` and `port`, the plain host and port the url names; `statements`, each by name:

| Key        | Meaning                                                                                              |
| ---------- | ---------------------------------------------------------------------------------------------------- |
| `access`   | `read` or `write`                                                                                    |
| `sql`      | one command of fixed SQL, its parameters `$1`, `$2` and on                                           |
| `params`   | the list of `{ name, type }` that fill `$1`, `$2` and on, in order                                   |
| `maxRows`  | the most rows a result may hold                                                                      |
| `maxBytes` | the most bytes the decoded rows may hold, within `live.maxAnswer` (1 MiB unless set, 16 MiB at most) |
| `timeout`  | the time limit of one call, such as `'5s'`, within `live.timeout` (30s unless set, 5m at most)       |
| `columns`  | each returned column as `{ type, dataClass }`                                                        |
| `examples` | optional rows Play answers with                                                                      |

Types: text, integer, bigint, numeric, boolean, date, timestamptz, uuid and jsonb. Each statement is the tool `<connection>/<statement>`: input the parameters, output `{rows, rowCount}`. No webhook.
