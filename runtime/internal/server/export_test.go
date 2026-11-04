package server

// WithBrokenSchema makes the set behave as when the embedded schema does not compile.
func (p *Plans) WithBrokenSchema(err error) {
	p.compile = func() (func([]byte) error, error) { return nil, err }
}
