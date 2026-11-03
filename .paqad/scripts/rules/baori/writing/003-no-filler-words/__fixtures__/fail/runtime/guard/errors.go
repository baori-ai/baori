package guard

import "errors"

// ErrNoPlan is returned when no plan is loaded.
var ErrNoPlan = errors.New("no plan loaded: obviously compile it first")
