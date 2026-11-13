package embedded

import _ "modernc.org/sqlite" // registers the pure-Go SQLite engine as the sqlite driver of database/sql

// sqliteDriver is the database/sql driver the store opens.
const sqliteDriver = "sqlite"
