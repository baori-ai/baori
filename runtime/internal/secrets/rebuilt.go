package secrets

import "sync"

// Rebuilt is a thing built from one secret, such as a model client from its key: it is built again, on use, once the
// secret's value changed, so a rotation reaches it within the cache time with no restart. A build that fails keeps the
// thing last built. A secret the reader no longer gives, as once its source was removed and the one extra cache period
// passed (ErrGone), refuses the thing, so no new call runs on a key nobody holds any more.
type Rebuilt[T any] struct {
	mu     sync.Mutex
	secret func() (string, error)
	build  func(value string) (T, error)
	held   string
	built  T
}

// NewRebuilt builds the thing from the secret's value now, and keeps the way to build it again.
func NewRebuilt[T any](secret func() (string, error), build func(value string) (T, error)) (*Rebuilt[T], error) {
	held, _ := secret()
	built, err := build(held)
	return &Rebuilt[T]{secret: secret, build: build, held: held, built: built}, err
}

// Current gives the thing built from the secret's current value, or the reader's error once it gives none.
func (r *Rebuilt[T]) Current() (T, error) {
	value, err := r.secret()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		var none T
		return none, err
	}
	if value == "" || value == r.held {
		return r.built, nil
	}
	if built, err := r.build(value); err == nil {
		r.held, r.built = value, built
	}
	return r.built, nil
}
