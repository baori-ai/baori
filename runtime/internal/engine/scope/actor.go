package scope

// SetActor sets the run's actor in the context: its kind, and its name and client when it has them. The guard alone
// decided it, so it is trusted.
func (s *Scope) SetActor(kind, name, client string) {
	value := map[string]any{"kind": kind}
	if name != "" {
		value["name"] = name
	}
	if client != "" {
		value["client"] = client
	}
	s.Set("actor", value, false)
}
