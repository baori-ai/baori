package server

// WithBrokenSchema makes the set behave as when the embedded schema does not compile.
func (p *Plans) WithBrokenSchema(err error) {
	p.ready = func() error { return err }
}
