# @baori/knowledge-postgres

The metadata of Baori's Postgres knowledge driver. It holds no logic and no database client: the guard keeps documents and passages in the knowledge tables of the store's own Postgres database and makes every search there.

- Kind `knowledge`, driver `postgres`, wire version 1, durable.
- Search by words always, through a full-text index. Search by meaning only when the database has the `vector` extension and a set names an embedding model; without either, search stays by words.
- The store's database: `config/store.ts` names the Postgres connection, and the build refuses this driver when it names none.

## Install

The package is private to this repository for now. A project lists it in its dependencies, and installing at the root links it:

```sh
npm install
```

## Example

```ts
import { driver } from '@baori/knowledge-postgres'

console.log(driver.abilities.meaning)
```

## Docs

See [Writing a driver](../../docs/instructions/drivers/README.md) and [The store](../../docs/instructions/store/README.md).
