# The store

The guard keeps runs, their steps and events, approvals, write operations, idempotency keys, rate limit buckets, memory records and knowledge documents in one store. A guard restart loses nothing, and guards on one Postgres store share their repeat keys and rate limits.

## Which store

- **Embedded, the default.** One local file, `storage/baori.db`, written by a pure-Go SQLite engine, so the guard stays one static binary. `baori dev` passes it to the guard with `--store`. The file is created on first start with its schema, and it and its side files (`-wal`, `-shm`, `.lock`, backups) are owner-only in an owner-only folder. Every connection sets `busy_timeout(5000)`, so a writer waits up to 5 seconds for a lock instead of failing at once, and `_txlock=immediate`, so a transaction takes the write lock when it begins and two writers never deadlock upgrading a read lock; the guard refuses an address missing either.
- **Postgres.** Declare a connection with `driver: 'postgres'` and its url read through `env()` in `config/connections.ts`, then name it in `config/store.ts`:

  ```ts
  import { defineStore } from 'baori'

  export const store = defineStore({ connection: 'orders-db' })
  ```

  `baori build` writes `.baori/store.json`; a missing connection, a connection that is not postgres, or any other field is a build error. TLS verifies the server certificate unless the url names an `sslmode`. Errors and doctor show the connection name, never the url.

  A url that sets `default_query_exec_mode=simple_protocol` stops the guard at start with a sentence naming the setting, since that mode writes values into the query text; remove the setting from the url (the statements of a postgres connection refuse it the same way). The store's connection pool has fixed limits, each overridable from the guard's environment; an invalid value stops the start naming the setting:

  | Setting                          | Default | Meaning                                                     |
  | -------------------------------- | ------- | ----------------------------------------------------------- |
  | `BAORI_STORE_MAX_OPEN_CONNS`     | `10`    | Most connections open at once, a whole number of at least 1 |
  | `BAORI_STORE_MAX_IDLE_CONNS`     | `5`     | Most idle connections kept, a whole number of at least 1    |
  | `BAORI_STORE_CONN_MAX_LIFETIME`  | `30m`   | Longest a connection is reused, a Go duration above zero    |
  | `BAORI_STORE_CONN_MAX_IDLE_TIME` | `5m`    | Longest a connection waits idle, a Go duration above zero   |

- **Memory.** `--store memory` keeps everything in the guard process. Go tests use it. It is no durable store: the guard prints one warning at start that its repeat keys and rate limits are neither shared with another guard nor kept across a restart, and otherwise behaves as before. Its month spend stays in the file `.baori/spend.jsonl`, locked across processes; a durable store keeps it in its own tables (version 8). `baori dev` never passes it: each root test dev run gets its own copy of the project, so it opens its own `storage/baori.db`. An empty `--store` is refused with a sentence rather than kept in memory.

## Git

`storage/` must be in `.gitignore`. `baori build` adds the line, also when a `.gitignore` higher up already ignores the folder, and the guard refuses to start on the embedded file when the project's `.gitignore` does not list it.

## Schema versions

The store records its schema version in itself. A store behind this guard is migrated forward on start, before any request is accepted; the embedded driver first copies the file to `storage/baori.db.v<version>.bak`, so going back to an older guard loses nothing. A store ahead of this guard, a corrupt file or a file held by a second guard stops the guard with one sentence naming the store and the next action; the file is never rewritten or started empty. Each schema step is re-runnable: tables, indexes and triggers use `IF NOT EXISTS`, and a step that adds a column first checks the column is absent, so a migration stopped part way runs again from the start without error.

## Run search (version 6)

Version 6 adds the columns run search reads to the runs table: `agent`, `error_code`, `finished`, `cost_amount`, `currency`, `tokens`, whether the run called a model and whether a cost is unknown, and `filled`. Each filter has one index ending in the sort key: `(agent, created, ord)`, `(status, created, ord)`, `(error_code, created, ord)` and `(created, ord)`.

- The columns are written in the same transaction that appends `RUN_STARTED`, `RUN_FINISHED`, `RUN_ERROR` and each `model.attempt`, so a run's cost is the sum of its stored usage events and nothing else. A cost is unknown when a model call reported no usage (`estimate` on its `model.attempt`); it is zero only for a run that called no model.
- `GET /api/runs?agent=&status=&code=&from=&to=&cursor=` gives 100 runs per page, newest first, with an opaque cursor on `(created, ord)`, never an offset. Every filter is a bound parameter; a bad filter or a forged cursor is refused with 400. `GET /api/runs/codes` lists the error codes seen, each with its run count and its description from the run error codes table of the [guard's error catalog](../../modules/guard/error-catalog.md). Both serve only the runs of agents the caller may see.
- Runs stored before version 6 are filled at start: the first batch before the guard serves, the rest in the background, 200 at a time, each run in its own short transaction that holds the run's row from reading its events to writing its columns and writes only a run not yet filled, so an event appended meanwhile waits and then adds to the filled cost. A filled run is marked, so the fill resumes after a restart. Until it ends, older runs may be missing from a filtered search, and each search page says `"filling": true`, which the run list shows as a note.
- Version 6 has a way down: `StepDown` drops its indexes and columns, so a guard that knows version 5 opens the store again.

## Knowledge re-reads (version 7)

Version 7 adds one table, `knowledge_rereads`, with at most one row per knowledge set: the set, the embedding model its stored vectors were made with, the model it is pinned to now, and the copy its sources are read into. A sync after a model change writes the row, a further change replaces it, and the switch removes it in the transaction that moves the copy into the set, so a guard restart resumes a re-read rather than forgetting it.

- The version is additive: it only creates the table, on the embedded file and on Postgres alike.
- Version 7 has a way down: `StepDown` drops the table, so a guard that knows version 6 opens the store again. A re-read pending at that moment is forgotten; its copy stays in the knowledge tables under the copy name and the next sync after migrating forward plans the re-read again and reads only what the copy still misses.

## Month spend (version 8)

Version 8 moves the month spend out of `.baori/spend.jsonl` into two tables of the run database, on the embedded file and on Postgres alike, so every guard on one database shares one month budget (remaining build, item B22a).

- `spend_months` has one row per agent and UTC calendar month: the settled money in whole nanos with its currency, the settled tokens, the started steps and the run time in milliseconds. `spend_calls` has one row per model call: whether its reservation is still open, and the reservation itself.
- A reservation inserts its month row when it is missing, locks it (`FOR UPDATE` on Postgres, the immediate write lock on the embedded file), reads the settled total and every open reservation, and writes the reservation only when it fits, all in one durable transaction. On Postgres it waits at most five seconds for the lock (`lock_timeout`), then fails, which the budget reads as reached.
- A settle or release closes the call's open reservation in the month it was reserved in; only a call that changes from open to closed adds its cost, so a repeat counts once. A settle for a call never reserved counts once, in its own month.
- An open reservation counts at its worst case until it is settled or released. A guard that stopped mid call leaves it counted until the month ends; the database cannot tell whether a guard on another machine still runs.
- A reservation that cannot be read, or a store that does not answer, refuses every call of that month as a reached budget, never as zero spend.
- Months older than the last twelve are deleted in batches of 500 when the guard opens the tables.
- No old spend file is imported: nothing was live when version 8 shipped. A guard on `--store memory` keeps the file as before.
- Version 8 steps down only while no month spend is kept: `StepDown` refuses with a sentence otherwise, since dropping the tables would reset every month budget to zero.

## Durability

An approval answer, a write step, a spent claim, an idempotency key, a memory write and an erase are on disk before they are acknowledged. Other run progress is committed in batches and reaches the disk with the next of those. If the store cannot write while an answer is saved, the answer is refused with a sentence and the approval stays pending. If the store does not answer when a call needs its repeat key or rate limit checked, the guard answers `503` with a plain reason, starts nothing and sends nothing, and the caller may retry.

A run the guard finds running when it starts is resumed from its record once its run lease has lapsed; it is not marked interrupted. Every step is kept, so a resumed run never repeats a settled step. A pending approval stays pending across a restart, and answering it finishes its run.

## Leases and ticket answers (version 9)

Version 9 adds two tables on the embedded file and on Postgres: `leases`, which says which guard drives a run or a knowledge sync, and `ticket_answers`, which keeps each slow tool answer until its run takes it.

- A run lease lasts 30 seconds and is renewed every 10 while the run is driven. A sync lease has the same term and is renewed the same way while the sync runs; a sync that loses it stops.
- Every guard start, serve and `guard wake` resumes each running run whose lease lapsed, and gives each waiting run its kept ticket answers not yet delivered. Both are read 100 at a time until none is left. An answer is marked delivered in the same write that saves its step result.
- One run that cannot be read or written, such as one a newer release planned before a rollback, stops no start: it is logged with its run id and left to the next sweep. A list of runs that cannot be read does stop the start.
- Before a run goes on, the guard reads which of its writes were sent and got no answer. While that list cannot be read the run does nothing and stays running, and a later sweep tries again.
- Version 9 steps down only while no ticket answer is kept, since a run waiting on it would never get it.

## Controls (version 10)

Version 10 adds two tables on the embedded file and on Postgres: `control_state`, one row with the control in force (none, Pause, Stop or Emergency stop), who applied it, when, the reason and a revision, and `control_records`, the append-only record of every control, undo, release, cancel and refused attempt. A move writes the state and its record in one transaction, only from the revision the caller read, so of two operators exactly one applies and the other is refused. Runs gain the statuses `queued` and `held`, kept in the existing `runs` table.

- Every guard process reads the state from the store when it decides, so a control applied by one is obeyed by all at once; there is no cache and no wait.
- A lease of the scope `queue` lets one guard at a time start the runs queued for later. The one second sweep and every guard start take it and start the queued runs once no Pause is in force, so a queued run starts even when the guard that queued it has stopped.
- Version 10 steps down only while no control is in force and no run is held or queued: `StepDown` refuses with a sentence otherwise, and with none it drops only the two control tables.

## Front desk (version 11)

Version 11 adds the `front_desk` table on the embedded file and on Postgres, keyed by scope and key, with a value of at most 64 KiB, a counter and a `NOT NULL` expiry, and an index on the expiry; it also adds an index on `ticket_answers(received)`. The desk keeps short-lived items that must not wake the run database: run status cards, approval copies, ticket checks, webhook de-duplication, wake claims, rate limits and short answers for callers who wait. Any other kind is refused, so memory and knowledge are never kept there.

- The desk interface is `Put`, `Get`, `Delete`, `Increment` and `Swap`. `Swap` is a compare-and-set: only while a live item under the key holds exactly the expected value and expiry does it replace that item, or delete it when the next item is nil, in one atomic step, and it says whether it changed anything.
- A run status card is a replaceable copy. When a card write fails, the failure is logged, the old card is removed and the run goes on, so readers fall back to the run database.
- Every item expires and a reader never sees an expired item; each write sweeps at most one batch of expired rows through the expiry index.
- The desk is never the only copy for long: a card is copied from the run database and replaceable, and the run database wins on disagreement.
- Every scope holds the tenant, so one tenant never reads or claims another's item.
- Wake claims, idempotency repeats and webhook de-duplication live on the desk. Rate limits are fixed-window counters: each window lets the route's allowance through, and a caller may pass up to twice the allowance across a window edge.
- A desk that cannot be reached refuses: the sender gets a retry-later answer, and nothing is let through.
- `--store memory` keeps a desk in the process, at most 100,000 items, which refuses a new key when full.
- Version 11 steps down freely: nothing on the desk is the only copy, so `StepDown` drops the table and the index with no refusal.

## Loop checkpoints (version 12)

Version 12 adds two tables on the embedded file and on Postgres: `loop_checkpoints`, one row per loop of a run with its bookmark, its carried value, how many items it has done and its status, and `loop_items`, the item results so far, keyed by run, loop and item key with an index on their order. A checkpoint and its batch of item results are written in one transaction, never per item: every 500 items or every 60 seconds, whichever comes first, and at the loop's end. A batch written again after a crash replaces the results it holds, so each item keeps one result.

- A guard that dies mid-loop goes on from the last checkpoint in the next guard process: at most one batch of items runs again.
- `--store memory` keeps the checkpoints in the process.
- Version 12 steps down only while no running run holds a checkpoint: `StepDown` refuses with a sentence otherwise, as the checkpoint is the only copy of how far the loop got, and with none it drops the two tables.

## Console sign-in (version 13)

Version 13 adds the console's sign-in tables on the embedded file and on Postgres: `console_pending`, one row per sign-in flow by the digest of its state, with its nonce, verifier, redirect and expiry; `console_sessions`, one row per session by digest with its issuer, subject, environment, company, sign-in time and its idle and absolute bounds; `console_nonces`, the ID-token nonces already used, by digest with an expiry; and `console_session_amr`, how each session's person signed in. Each table is swept through its expiry index.

- A flow, a session and a nonce are each keyed by a digest, never by the token itself.
- Version 13 steps down freely: nothing in these tables is the only copy, so `StepDown` drops the four tables with no refusal, and a person signs in again.

## Learning, versions and the picture (version 14)

Version 14 is one step on the embedded file, on Postgres and on the RDS Data API store (which takes the Postgres list). It adds seventeen tables, an index set and one column, in three halves.

**The run tenant.** `runs.tenant` (`TEXT NOT NULL DEFAULT 'default'`) gives a run its tenant. The guard reads it from `BAORI_TENANT` and `default` when unset, and scopes every wake claim, repeat and status card of the front desk under it (D-01M809MZE1QQCSR2WJHTJ3WZC2). A run kept before version 14 reads as `default`. The proof is `TestRunsKeepTheirTenant` on both stores.

**Entry versions.** `entry_versions` keeps one row per version of a memory record or a knowledge document: tenant, family (`memory` or `knowledge`), set, entry, version, body, origin, state, time, and, when they apply, the run, agent, writer, lesson, approver and evidence, with an index on tenant, subject kind and subject digest so a subject's versions can be shown and erased. Only the last 10 versions of an entry stay (`TestTheLastTenVersionsAreKept`). `knowledge_documents` gains nullable columns for the learning block: origin, state, lesson, approver, evidence and entry version. A null state means approved, so every document written before version 14 stays readable (`TestDocumentsBeforeVersion14StayReadable`). A waiting entry is unreadable on every read path and an erased subject never comes back (`TestAWaitingEntryIsUnreadableOnEveryReadPath`, `TestAnErasedSubjectNeverComesBack`).

**Momo's tables.** `learning_lessons` (one row per lesson, with a unique index that allows one open proposal per tenant and fingerprint), `learning_refused`, `learning_cases` (kept good cases and exposing cases), `learning_tickets` (pending, created, shipped), `learning_switches` (an agent, or `*` for every agent, with who set it), `learning_numbers` (an agent's weekly row), `learning_cursors` (where each agent's last scan stopped, and the weekly health report as `report:<week>`, D-01M80ARNB8C2E9JP3SE4DEVWHX) and `learning_teach`.

**The picture.** `brain_things` (with a partial index for the stuck rule), `brain_keys` (unique by tenant, tool, name and value; personal values are keyed digests, never the value), `brain_links` (`belongs-to` or `same-as`), `brain_happenings` (unique by tenant, tool and source id), `brain_touches`, `brain_waiting`, `brain_unhandled` and `brain_flags` (`stuck` or `join`). Happenings follow the run record retention sweep (D-01M805G9W4HNPPPQZS0BA54WVN).

- Every table holds the tenant, and a read or a write names it.
- Subject erasure reaches every version 14 table, the entry versions and waiting entries included (`TestErasureCoversEveryVersion14Table`, `TestErasureCoversVersionsAndWaitingEntries`).
- The migration runs again from the start without error on both stores (`TestVersion14MigratesBothStoresAndReruns`).
- Version 14 steps down only while it holds nothing: `StepDown` refuses with "version 14 holds learned entries, lessons, tickets or happenings; nothing was dropped" while any of the seventeen tables, or a learned knowledge document, has a row, because these rows are the only copy of what was learned (`TestVersion14StepDownRefusesWhileRowsExist`). With none, it drops the tables and goes back to version 13, and forward again.
- The Data API store passes the same version 14 suite behind the `dockerproofs` tag (`TestDataAPIConformanceCoversVersion14`).

## Memory

In fakes mode, `baori dev` keeps remembered customers for the session only, so it forgets them on restart. In live mode with `BAORI_MEMORY_KEY` set, memory records live in the store and survive a restart. Personal fields are sealed before the store sees them, and the memory key is never written under `storage/`. Losing the memory key makes the stored personal fields unreadable.

Erase removes the record, and the embedded file vacuums so the erased bytes are gone from the file before erase is reported done.

## Run inputs

The input a run was started with is sealed before its row is written, on the embedded file and on Postgres, and opened when the guard reads the run. In live mode the key comes from `BAORI_MEMORY_KEY` when it is set, under a label of its own; fakes mode never loads that key. Otherwise the guard makes `input.key` beside the store file on first start, 32 random bytes, owner-only, and reads it on every later start. Keep that file with the store: without it the stored inputs do not open, and reading such a run fails with a sentence. A live guard on Postgres refuses to start while `BAORI_MEMORY_KEY` is unset, with a sentence naming it, since every host that shares the database must seal under the same key; set it to the same value on every host. A run stored before sealing is read as it was written and sealed at its next write. Erase removes the sealed input. The key that signs slow tool tickets is derived from the same root, so changing `BAORI_MEMORY_KEY` or `input.key` breaks every open ticket: an answer to one is refused, and its run stays waiting.

## Knowledge

The knowledge tables come from the same migrations on both stores. The embedded file searches them by words; Postgres also searches by meaning when the server has the `vector` extension. See [the Knowledge module](../../modules/knowledge/features/drivers/technical.md).

## Doctor

`baori doctor` shows a store line like a connection: a green dot, the file path or connection name and the schema version, or a red dot with the reason when the file is not writable or its schema is ahead. It asks `guard store`, which prints one JSON line, so TypeScript never reads the store file.

## Reset the dev store

Stop the guard, then remove `storage/baori.db` and its side files, and `storage/input.key` with them. The next start creates an empty store and a new key.

## Tests

Go tests run on the memory store unless `BAORI_TEST_STORE=embedded` is set, which gives each test a fresh `storage/baori.db` under its temporary folder; the guard-load acceptance suite sets it. The Postgres tests skip themselves unless `BAORI_STORE_POSTGRES_URL` names a server, so `internal/store/postgres` reaches the 95% coverage floor only when it is set, as in the `store-postgres` CI job; the coverage check holds that package to the floor only then.
