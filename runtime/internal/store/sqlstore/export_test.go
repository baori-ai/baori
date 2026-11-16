package sqlstore

// HookFill runs fn for each run the fill has read, before it writes the run's columns.
func (s *Store) HookFill(fn func(id string)) {
	s.fillHook = fn
}

// Waits counts the calls that have waited for a connection of the store's pool.
func (s *Store) Waits() int64 {
	return s.db.Stats().WaitCount
}
