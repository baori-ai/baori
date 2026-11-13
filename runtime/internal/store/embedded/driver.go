package embedded

import (
	"database/sql/driver"

	"modernc.org/sqlite"
)

// sqliteDriver is the database/sql driver the store opens: the pure-Go SQLite engine, which registers itself under
// this name when its package is loaded.
const sqliteDriver = "sqlite"

// The store needs the engine loaded, so its driver is named here rather than imported for its side effect alone.
var _ driver.Driver = (*sqlite.Driver)(nil)
