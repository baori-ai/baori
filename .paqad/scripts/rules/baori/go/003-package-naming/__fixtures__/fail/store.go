package store

type Store struct{ name string }

// GetName returns the store name.
func (s *Store) GetName() string {
	return s.name
}
