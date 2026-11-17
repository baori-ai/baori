# MySQL: business

An agent reads and changes the owner's own MySQL database only through the statements the owner wrote down beside the connection: fixed SQL, typed parameters, one for each `?`, and limits on rows, size and time. The agent never writes SQL and never puts a value into it; every value is sent bound. A read can never write: it runs in a READ ONLY transaction that is always rolled back, and a statement marked read that writes is refused by the database and named as mislabelled. The build refuses a statement that would commit, lock, reach files or stall, such as DDL, `LOCK TABLES`, `INTO OUTFILE`, `SLEEP` or a session `SET`, and a read that writes or calls a procedure. Every write waits for a person to approve it as bound, runs once and reports how many rows it changed. A write whose answer is lost is reported unknown and parked for a person, never run twice. The database may sit on a private network or on the same machine; the guard reaches only the host and port the connection names.

READ ONLY does not mean no side effects: MySQL still lets such a transaction change temporary tables. For a project that only reads, give the connection a MySQL user with no write grants.

Money stays exact: a DECIMAL is answered as its exact text, never rounded through a float. Times are answered in UTC.

What it does not do: run SQL an agent writes, build SQL from values, run more than one statement per call, read local files for `LOAD DATA LOCAL`, own tables, migrate or run DDL for the project, answer a result cut short, or connect to MariaDB, which is not a target.
