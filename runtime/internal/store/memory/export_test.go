package memory

// RepeatMarks counts the entries the repeat order holds, so a test can see it never outgrows the records.
func (m *Store) RepeatMarks() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.repeats.order.Len()
}
