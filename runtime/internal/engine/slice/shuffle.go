package slice

import (
	"fmt"
	"math/rand/v2"
	"sync"
)

// The ways a guard runs the lanes of a for each loop, as guard serve --lanes says. Policy is the slice policy's lanes
// in item order; in-order runs one item at a time; shuffled starts the items of each page in a shuffled order, so a
// hidden dependency between items shows as a different result (section 7, B17).
const (
	LanesPolicy   = "policy"
	LanesInOrder  = "in-order"
	LanesShuffled = "shuffled"
)

// Lanes is how a guard runs a for each loop's lanes. The zero value is the slice policy's lanes in item order.
type Lanes struct {
	// InOrder runs every loop one item at a time, whatever the policy says.
	InOrder bool
	// Shuffled starts the items of each page in an order drawn from Seed.
	Shuffled bool
	Seed     uint64
}

// LanesNamed reads the --lanes setting: policy, in-order or shuffled, the shuffle drawn from seed.
func LanesNamed(name string, seed uint64) (Lanes, error) {
	switch name {
	case LanesPolicy, "":
		return Lanes{}, nil
	case LanesInOrder:
		return Lanes{InOrder: true}, nil
	case LanesShuffled:
		return Lanes{Shuffled: true, Seed: seed}, nil
	}
	return Lanes{}, fmt.Errorf("--lanes is %s, %s or %s, found %q", LanesPolicy, LanesInOrder, LanesShuffled, name)
}

// Cap gives the lanes a loop runs in: one when every loop runs in order, else what the policy allowed.
func (l Lanes) Cap(allowed int) int {
	if l.InOrder {
		return 1
	}
	return allowed
}

// Order gives the order the n items of one page start in, or nil for item order. Results are still kept in item
// order, so only a loop whose items secretly depend on each other gives a different result.
func (l Lanes) Order() func(n int) []int {
	if !l.Shuffled {
		return nil
	}
	draw := rand.New(rand.NewPCG(l.Seed, l.Seed^0x9e3779b97f4a7c15)) //nolint:gosec // a test order, not a secret
	var mu sync.Mutex
	return func(n int) []int {
		mu.Lock()
		defer mu.Unlock()
		return draw.Perm(n)
	}
}
