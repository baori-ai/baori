package embedded

import "context"

// Abandon drops the store as a killed process would: the lock goes with the process, the file is never closed.
func (s *Store) Abandon() {
	_ = s.lock.Close()
}

// OpenAt opens a store whose schema stops at a version, as an older guard would leave it.
func OpenAt(ctx context.Context, path string, version int) (*Store, error) {
	return openWith(ctx, sqliteDriver, path, steps()[:version])
}

// OpenAhead opens a store with one schema step more than this guard knows, as a newer guard would leave it.
func OpenAhead(ctx context.Context, path string) (*Store, error) {
	return openWith(ctx, sqliteDriver, path, append(steps(), []string{`CREATE TABLE newer (id TEXT)`}))
}

// ReadOnly makes every write fail, as a full disk would, or lets writes through again.
func (s *Store) ReadOnly(on bool) error {
	statement := `PRAGMA query_only = OFF`
	if on {
		statement = `PRAGMA query_only = ON`
	}
	_, err := s.db.ExecContext(context.Background(), statement)
	return err
}

// Steps is the embedded schema, one list of statements per version.
func Steps() [][]string {
	return steps()
}
