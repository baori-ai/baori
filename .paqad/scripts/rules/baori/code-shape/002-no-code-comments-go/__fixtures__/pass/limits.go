package guard

// Limits caps a run.
type Limits struct {
	// MaxSteps is the most steps one run may take.
	MaxSteps int
	Wrap     func(error) error
}

// Default returns the limits a run gets when the manifest sets none.
func Default() Limits {
	return Limits{MaxSteps: 50, Wrap: func(err error) error { return err }} //nolint:mnd
}
