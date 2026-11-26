// Package reconcile is the reconcile case a restored Egret opens: while it is open the connector applies nothing
// wider, a removal re-applies by itself and a widening waits for an owner.
package reconcile

import (
	"slices"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// Case is a reconcile case: open when a restored Egret reports a document the connector has no record of applying.
// While a case is open the connector applies nothing wider; a removal re-applies by itself and a widening waits.
type Case struct {
	open bool
}

// Open opens the case.
func (c *Case) Open() {
	c.open = true
}

// Close closes the case once an owner has confirmed.
func (c *Case) Close() {
	c.open = false
}

// IsOpen says whether the case is open.
func (c *Case) IsOpen() bool {
	return c.open
}

// Change is what a new permission snapshot does to the grants: a removal narrows, a widening adds.
type Change int

// The kinds of change a snapshot makes.
const (
	NoChange Change = iota
	Removal
	Widening
)

// Classify says whether a new snapshot removes grants, widens them, or does neither. A snapshot that both adds and
// removes counts as a widening, since it grants something not held before.
func Classify(before, after egret.PermissionSnapshot) Change {
	widened := false
	removed := false
	for _, grant := range after.Grants {
		if !slices.Contains(before.Grants, grant) {
			widened = true
		}
	}
	for _, grant := range before.Grants {
		if !slices.Contains(after.Grants, grant) {
			removed = true
		}
	}
	switch {
	case widened:
		return Widening
	case removed:
		return Removal
	default:
		return NoChange
	}
}

// Admits says whether the connector may apply a change now. A removal re-applies by itself at any time. A widening
// waits for an owner while a case is open; nothing wider is applied until the case is closed.
func (c *Case) Admits(change Change) bool {
	if change == Widening {
		return !c.open
	}
	return true
}
