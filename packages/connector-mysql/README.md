# @baori/connector-mysql

The MySQL connector for Baori. A mysql connection declares statements in `config/*.ts`, and each statement becomes the tool `<connection>/<statement>`. The guard runs it with the MySQL driver at the one host and port the connection names. It targets MySQL 8.4; MariaDB is not a target.

## Install

```sh
npm install @baori/connector-mysql
```

The statement keys, the limits and how the guard runs them are on the [MySQL connector pages](../../docs/modules/connectors/features/mysql/api.md).

## Declare statements

```ts
import { defineConnections, env } from 'baori/config'

export default defineConnections({
  sales: {
    driver: 'mysql',
    dsn: env('SALES_MYSQL_DSN'),
    host: 'db.internal.example',
    port: 3306,
    statements: {
      'find-orders': {
        access: 'read',
        sql: 'SELECT id, status, price FROM orders WHERE status = ? AND region = ?',
        params: [
          { name: 'status', type: 'text' },
          { name: 'region', type: 'text' },
        ],
        maxRows: 50,
        maxBytes: 65536,
        timeout: '5s',
        columns: {
          id: { type: 'bigint', dataClass: 'public' },
          status: { type: 'text', dataClass: 'public' },
          price: { type: 'decimal', dataClass: 'internal' },
        },
      },
    },
  },
})
```

- `dsn` is a Go MySQL driver DSN, such as `user:password@tcp(db.internal.example:3306)/shop?tls=true`, read through `env()` only. It is never in an answer, an error or a log line.
- Each statement is one command of fixed SQL. Each `?` takes one parameter, in the order `params` lists them. A statement whose `?` count differs from its parameters stops the build. Values are always sent bound in a server-side prepared statement, never written into the SQL.
- Types: text, integer, bigint, decimal, double, boolean, date, datetime, bit, binary and json.
- Every statement needs a row limit, a size limit and a time limit, within the connection's live policy, as for Postgres.
- Every column needs a data class. A result with a column the statement does not declare is refused.
- `host` and `port` must be the host and port the dsn names. The guard dials only them, through the fence, at any address they answer: public, private or this machine. Every connection that is not a database still refuses loopback.

## How a column maps

| MySQL column            | Declared type | In the answer                                                                     |
| ----------------------- | ------------- | --------------------------------------------------------------------------------- |
| DECIMAL                 | decimal       | the exact text the server sends, such as `"1234567890.0123456789"`, never a float |
| DATETIME and TIMESTAMP  | datetime      | RFC 3339 in UTC, such as `"2026-01-15T09:30:00.5Z"`                               |
| DATE                    | date          | `YYYY-MM-DD`                                                                      |
| BIT(n)                  | bit           | a whole number, the bits read big-endian                                          |
| BIT(1) or TINYINT(1)    | boolean       | true or false                                                                     |
| BINARY, VARBINARY, BLOB | binary        | base64                                                                            |
| JSON                    | json          | the value it holds                                                                |

The guard sets the session time zone to UTC (`+00:00`) before each statement, so the server sends a TIMESTAMP in UTC. A DATETIME has no zone: MySQL returns it as it was written, so the guard reads it as UTC. Store DATETIME values in UTC. A datetime parameter is RFC 3339 and is sent in UTC.

## How a statement runs

- Each call opens its own connection and closes it after, so nothing set for one statement carries over to the next.
- Before the statement the guard runs `SET SESSION time_zone = '+00:00'`, `SET SESSION max_execution_time` to the statement's limit and `SET SESSION innodb_lock_wait_timeout` to the limit in whole seconds, rounded up.
- A read runs inside `START TRANSACTION READ ONLY` and is always rolled back. A read that writes is refused by the server with error 1792 (SQLSTATE 25006), and the guard names it as mislabelled. READ ONLY still allows changes to temporary tables; for a project that only reads, sign in as a user with no write grants.
- `MAX_EXECUTION_TIME` bounds only a read-only SELECT on the server, and a SELECT it stops fails with error 3024. A write, or any statement that is not a SELECT, is bounded by the call's own deadline. An optimizer hint `MAX_EXECUTION_TIME(N)` in the SQL takes the place of the session value for that SELECT.
- A write runs only after its bound approval, in its own transaction, is rolled back on any error and is never retried. When the answer to its COMMIT is lost, the outcome is unknown and the run parks for a person.
- A result past maxRows or maxBytes is refused whole, never cut short.

## What the guard sets on the driver

- `tls=true` connects with TLS and checks the server's certificate for the host the dsn names. `tls=skip-verify`, `tls=preferred` and a custom TLS name are refused, so a certificate is never skipped and the driver never falls back to plaintext. With no `tls`, the connection is plain, for a database on the same machine or a private network.
- `interpolateParams=true` is refused, because it writes values into the query text.
- `allowAllFiles` and `multiStatements` are always set to false, whatever the dsn says, so `LOAD DATA LOCAL` reads no file and one call runs one statement. Cleartext and old passwords are off, and the dsn's `readTimeout` and `writeTimeout` are dropped so they never stop a statement before its own limit.
- Only TCP is allowed: a unix socket cannot go through the fence.

## On fakes

Play needs no database: a statement answers its declared `examples` rows, or rows made from its column types when it declares none: `"1.50"` for decimal, an RFC 3339 time for datetime, `1` for bit, `true` for boolean and `"AAEC"` for binary.
