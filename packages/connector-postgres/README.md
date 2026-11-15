# @baori/connector-postgres

The Postgres connector for Baori. A postgres connection that declares statements in `config/*.ts` is a connector connection: each statement becomes the tool `<connection>/<statement>`, and the guard runs it over pgx at the one host and port the connection names. A postgres connection with no statements stays the store's connection, so one project may hold both.

```sh
npm install @baori/connector-postgres
```

The statement keys, the limits and how the guard runs them are on the [Postgres connector pages](../../docs/modules/connectors/features/postgres/api.md).

## Declare statements

```ts
import { defineConnections, env } from 'baori/config'

export default defineConnections({
  orders: {
    driver: 'postgres',
    url: env('ORDERS_DATABASE_URL'),
    host: 'db.internal.example',
    port: 5432,
    statements: {
      'find-orders': {
        access: 'read',
        sql: 'SELECT id, status FROM orders WHERE status = $1',
        params: [{ name: 'status', type: 'text' }],
        maxRows: 50,
        maxBytes: 65536,
        timeout: '5s',
        columns: {
          id: { type: 'bigint', dataClass: 'public' },
          status: { type: 'text', dataClass: 'public' },
        },
        examples: [{ id: 1, status: 'open' }],
      },
    },
  },
})
```

- Each statement is one command of fixed SQL. Its parameters fill `$1`, `$2` and on, in the order `params` lists them, and are only ever sent bound, never written into the SQL.
- Types: text, integer, bigint, numeric, boolean, date, timestamptz, uuid and jsonb.
- Every statement needs a row limit, a size limit and a time limit. maxBytes stays within the connection's `live.maxAnswer` (1 MiB unless set, 16 MiB at most) and timeout within its `live.timeout` (30s unless set, 5m at most).
- Every column needs a data class. A result with a column the statement does not declare is refused.
- `host` and `port` must be the host and port the url names. The guard dials only them, at any address they answer, public, private or this machine.

## How a statement runs

- A read runs inside `BEGIN READ ONLY` with `SET LOCAL statement_timeout` and is always rolled back. A read statement that writes is refused by the database with SQLSTATE 25006, and the guard names it as mislabelled.
- READ ONLY does not mean no side effects: Postgres still allows writes to temporary tables, NOTIFY, advisory locks, and calls such as dblink that open their own connection. For a project that only reads, sign in as a database role with no write grants.
- A result past maxRows or maxBytes is refused whole, never cut short.
- A write runs only after its bound approval, in its own transaction, is rolled back on any error and is never retried. When the answer to its COMMIT is lost, the outcome is unknown and the run parks for a person.

## On fakes

Play needs no database: a statement answers its declared `examples` rows, or rows made from its column types when it declares none.
