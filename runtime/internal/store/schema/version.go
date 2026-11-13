// Package schema decides what a durable store does with the schema version it finds: create it, migrate it forward,
// start on it or refuse it. The decision is the same for the embedded file and Postgres.
package schema

import (
	"errors"
	"fmt"
)

// Action is what a store does with the schema it found.
type Action int

// The actions, from a store that holds nothing yet to one this guard must not touch.
const (
	Create Action = iota
	Migrate
	Start
)

// ErrAhead marks a store written by a newer guard. This guard refuses it rather than write to it.
var ErrAhead = errors.New("the store was written by a newer guard")

// AheadError says which store is ahead of this guard and what to do about it.
type AheadError struct {
	Store   string
	Found   int
	Current int
}

// Error gives the sentence.
func (e *AheadError) Error() string {
	return fmt.Sprintf("the store %s is at schema version %d and this guard knows up to %d, so it will not start on it; "+
		"run the newer guard that wrote it, or restore the backup taken before that guard migrated it", e.Store,
		e.Found, e.Current)
}

// Is matches ErrAhead.
func (e *AheadError) Is(target error) bool {
	return target == ErrAhead
}

// Decide gives the action for the version found in a store against the version this guard is at. A store holding no
// version is created; one behind is migrated forward; one ahead is refused with a sentence and never rewritten.
func Decide(name string, found, current int) (Action, error) {
	switch {
	case found == 0:
		return Create, nil
	case found < current:
		return Migrate, nil
	case found == current:
		return Start, nil
	default:
		return Start, &AheadError{Store: name, Found: found, Current: current}
	}
}

// Behind says, for the guard's log, that a store is being migrated forward.
func Behind(name string, found, current int) string {
	return fmt.Sprintf("the store %s is at schema version %d, migrating it forward to %d", name, found, current)
}
