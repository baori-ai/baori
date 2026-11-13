# @baori/memory-postgres

The metadata of Baori's Postgres memory driver. It holds no logic and no database client: the guard reads and writes every memory record in the `memory_records` table of the store's own Postgres database, with personal fields sealed before they reach it.

- Kind `memory`, driver `postgres`, wire version 1, durable.
- The store's database: `config/store.ts` names the Postgres connection, and the build refuses this driver when it names none.
- Expired records are swept at most once a minute through the `(tenant, expires)` index.

## Install

The package is private to this repository for now. A project lists it in its dependencies, and installing at the root links it:

```sh
npm install
```

## Example

```ts
import { driver } from '@baori/memory-postgres'

console.log(driver.kind, driver.durable)
```

## Docs

See [Writing a driver](../../docs/instructions/drivers/README.md) and [The store](../../docs/instructions/store/README.md).
