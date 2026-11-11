package door

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// RepeatWindow is how long a repeated call or delivery answers the run it first started, when its route states none.
// It outlasts Stripe's retries, which stop after 3 days.
const RepeatWindow = 72 * time.Hour

// The sentences of a repeat refused for another body.
const (
	OtherRequest = "This Idempotency-Key was already used for a different request. " +
		"Send a new key for a new request."
	OtherDelivery = "This delivery id was already used for a different delivery. " +
		"Send a new delivery id for a new delivery."
)

// ErrOtherBody marks a repeat key sent again with a different body.
var ErrOtherBody = errors.New("the repeat key was already used for a different body")

// RepeatKey is one repeatable call: who and where it came from, its key, the digest of its body, and its window.
type RepeatKey struct {
	Scope  string
	Key    string
	Digest string
	Window time.Duration
	Now    time.Time
}

// Answer is the run a repeatable call started, and whether it was started by an earlier call.
type Answer struct {
	RunID    string
	Replayed bool
}

// Digest is the hex SHA-256 of a raw body, what a repeat compares.
func Digest(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// Repeats makes one repeat key start at most one run within its window. Parallel calls with one key wait for the first
// to have its run id; calls with other keys never wait on them.
type Repeats struct {
	store store.Store
	mu    sync.Mutex
	held  map[string]*turn
}

type turn struct {
	sync.Mutex
	waiting int
}

// NewRepeats keeps its records in a store.
func NewRepeats(records store.Store) *Repeats {
	return &Repeats{store: records, held: map[string]*turn{}}
}

func (r *Repeats) lock(id string) func() {
	r.mu.Lock()
	held, ok := r.held[id]
	if !ok {
		held = &turn{}
		r.held[id] = held
	}
	held.waiting++
	r.mu.Unlock()
	held.Lock()
	return func() {
		held.Unlock()
		r.mu.Lock()
		held.waiting--
		if held.waiting == 0 {
			delete(r.held, id)
		}
		r.mu.Unlock()
	}
}

// Once answers a repeat key with the run it started within its window, refuses it with ErrOtherBody when its body
// differs, and otherwise starts the run. A start that fails saves nothing, so a retry starts fresh.
func (r *Repeats) Once(key RepeatKey, start func() (string, error)) (Answer, error) {
	unlock := r.lock(key.Scope + "\x00" + key.Key)
	defer unlock()
	found, ok, err := r.store.Repeat(key.Scope, key.Key, key.Now)
	if err != nil {
		return Answer{}, fmt.Errorf("reading the repeat record: %w", err)
	}
	if ok {
		if found.Digest != key.Digest {
			return Answer{}, ErrOtherBody
		}
		return Answer{RunID: found.RunID, Replayed: true}, nil
	}
	runID, err := start()
	if err != nil {
		return Answer{}, err
	}
	window := key.Window
	if window <= 0 {
		window = RepeatWindow
	}
	record := store.Repeat{
		Scope: key.Scope, Key: key.Key, Digest: key.Digest, RunID: runID, Expires: key.Now.Add(window),
	}
	if err := r.store.SaveRepeat(record); err != nil {
		return Answer{RunID: runID}, fmt.Errorf("remembering the repeat record of %s: %w", runID, err)
	}
	return Answer{RunID: runID}, nil
}
