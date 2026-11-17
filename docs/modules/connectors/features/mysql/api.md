# MySQL: api

Driver `mysql` from `@baori/connector-mysql`, transport `mysql`. Every mysql connection declares `statements`; there is no mysql store. Settings: `dsn` through `env()`, a Go MySQL driver DSN such as `user:password@tcp(db.internal.example:3306)/shop?tls=true`; `host` and `port`, the plain host and port the dsn names; `statements`, each by name:

| Key        | Meaning                                                                                              |
| ---------- | ---------------------------------------------------------------------------------------------------- |
| `access`   | `read` or `write`                                                                                    |
| `sql`      | one statement of fixed SQL, each parameter a `?`                                                     |
| `params`   | the list of `{ name, type }`, one for each `?`, in order                                             |
| `maxRows`  | the most rows a result may hold                                                                      |
| `maxBytes` | the most bytes the decoded rows may hold, within `live.maxAnswer` (1 MiB unless set, 16 MiB at most) |
| `timeout`  | the time limit of one call, such as `'5s'`, within `live.timeout` (30s unless set, 5m at most)       |
| `columns`  | each returned column as `{ type, dataClass }`                                                        |
| `examples` | optional rows Play answers with                                                                      |

Types, and how a column is answered:

| Type       | MySQL columns             | Answer                              | Parameter                    |
| ---------- | ------------------------- | ----------------------------------- | ---------------------------- |
| `text`     | CHAR, VARCHAR, TEXT, ENUM | string                              | string                       |
| `integer`  | TINYINT to INT            | number                              | whole number                 |
| `bigint`   | BIGINT                    | number                              | whole number                 |
| `decimal`  | DECIMAL, NUMERIC          | the exact text, such as `"1.50"`    | the same text                |
| `double`   | FLOAT, DOUBLE             | number                              | number                       |
| `boolean`  | BIT(1), TINYINT(1)        | true or false                       | true or false                |
| `date`     | DATE                      | `YYYY-MM-DD`                        | `YYYY-MM-DD`                 |
| `datetime` | DATETIME, TIMESTAMP       | RFC 3339 in UTC                     | RFC 3339, sent in UTC        |
| `bit`      | BIT(n)                    | a whole number, the bits big-endian | a whole number               |
| `binary`   | BINARY, VARBINARY, BLOB   | base64                              | base64                       |
| `json`     | JSON                      | the value it holds                  | any value, sent as JSON text |

Each statement is the tool `<connection>/<statement>`: input the parameters, output `{rows, rowCount}`; its compiled `statement` block carries `dialect: "mysql"`. A statement whose `?` count is not its parameter count stops the build. No webhook.
