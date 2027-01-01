package sqlstore

// HookFill runs fn for each run the fill has read, before it writes the run's columns.
func (s *Store) HookFill(fn func(id string)) {
	s.fillHook = fn
}

// Waits counts the calls that have waited for a connection of the store's pool.
func (s *Store) Waits() int64 {
	return s.db.Stats().WaitCount
}

// AsBeforeSix leaves a run as the upgrade to version 6 does: its search columns empty, waiting for the fill.
func (s *Store) AsBeforeSix(runID string) error {
	_, err := s.db.ExecContext(s.ctx(), s.q(`UPDATE runs SET agent = NULL, filled = 0 WHERE id = ?`), runID)
	return err
}
