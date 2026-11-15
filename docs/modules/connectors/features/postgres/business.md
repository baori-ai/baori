# Postgres: business

An agent reads and changes the owner's own database only through the statements the owner wrote down beside the connection: fixed SQL, typed parameters, and limits on rows, size and time. A read can never write: it runs in a READ ONLY transaction that is always rolled back, and a statement marked read that writes is refused by the database and named as mislabelled. Every write waits for a person to approve it as bound, showing its parameters, whatever the rows read before it say, runs once, and reports how many rows it changed. A write whose answer is lost is reported unknown and parked for a person, never run twice. The database may sit on a private network or on the same machine; the guard reaches only the host and port the connection names.

READ ONLY does not mean no side effects: Postgres still lets such a transaction write temporary tables, send NOTIFY, take advisory locks and call dblink, which opens its own connection. For a project that only reads, give the connection a database role with no write grants.

What it does not do: run SQL an agent writes, build SQL from values, run more than one command per statement, own tables, migrate or run DDL for the project, or answer a result cut short.
