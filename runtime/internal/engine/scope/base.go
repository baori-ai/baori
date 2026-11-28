package scope

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"sync"
)

// Base is the context a loop's items share: a frozen copy of the scope's values when its first item began, with its
// digest made once. The engine sends it to the worker once and each item call names it by digest, so
// an item call carries only what the item itself set (FR-18).
type Base struct {
	values map[string]any
	once   sync.Once
	size   int
	digest string
	err    error
}

// Digest gives the hex SHA-256 digest of the base's JSON text and the size of that text, made once. The text itself
// is not kept: a loop inside a loop makes a base per outer item, and holding every text would hold the list again
// and again.
func (b *Base) Digest() (string, int, error) {
	b.once.Do(func() {
		var text []byte
		text, b.digest, b.err = b.encode()
		b.size = len(text)
	})
	return b.digest, b.size, b.err
}

// Text gives the base's JSON text again, with its digest, for the worker to hold.
func (b *Base) Text() ([]byte, string, error) {
	return b.encode()
}

func (b *Base) encode() ([]byte, string, error) {
	text, err := json.Marshal(b.values)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(text)
	return text, hex.EncodeToString(sum[:]), nil
}

// Joined gives the full context of an item: the base with what the item set laid over it.
func (b *Base) Joined(own map[string]any) map[string]any {
	joined := maps.Clone(b.values)
	maps.Copy(joined, own)
	return joined
}

// Slim is a scope's context split for the worker: the base its loop shares, nil for a scope no loop made, and the
// values set on this scope since its loop made it.
func (s *Scope) Slim() (*Base, map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.base == nil {
		return nil, maps.Clone(s.values)
	}
	own := make(map[string]any, len(s.own))
	for key := range s.own {
		own[key] = s.values[key]
	}
	return s.base, own
}

// frozen gives the base the scope's children share while nothing is set on it: every item of one loop pass gets the
// same base, so its digest is made and sent once. The caller holds the lock.
func (s *Scope) frozen() *Base {
	if s.shared == nil || s.sharedAt != s.sets {
		s.shared, s.sharedAt = &Base{values: maps.Clone(s.values)}, s.sets
	}
	return s.shared
}
