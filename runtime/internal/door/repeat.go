package door

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// PendingLease is how long a claim whose run has not started holds its key. A claim past it was left by a start that
// crashed, so the next claim takes the key over instead of waiting out the window.
const PendingLease = 30 * time.Second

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

// Pending is the sentence for a repeat key another guard on the same store has claimed and not yet started.
const Pending = "This key is already starting a run on another guard of this store. " +
	"Send it again in a moment to get that run."

// StoreDown is the sentence for a call the guard could not check, as its store did not answer.
const StoreDown = "The guard cannot reach its store to check this call's repeat key or rate limit, so nothing was " +
	"sent. Try again in a moment."

// ErrOtherBody marks a repeat key sent again with a different body.
var ErrOtherBody = errors.New("the repeat key was already used for a different body")

// ErrPending marks a repeat key claimed by another guard whose run has not started yet.
var ErrPending = errors.New("the repeat key is claimed and its run has not started yet")

// ErrTakenOver marks a run whose start outlasted its claim's lease while another guard took the key over: the run
// started, but the key keeps the other guard's run.
var ErrTakenOver = errors.New("another guard took the repeat key over while this run was starting, so the key " +
	"keeps that guard's run")

// ErrStoreDown marks a repeat or limit check the store did not answer, so nothing was started or sent.
var ErrStoreDown = errors.New("the store cannot be reached")

// RepeatRefused gives the status and sentence of a repeat the door refuses: 422 for another body, 409 for a key
// another guard is starting, and 503 when the store did not answer.
func RepeatRefused(err error, path string) (int, string, bool) {
	switch {
	case errors.Is(err, ErrOtherBody):
		return http.StatusUnprocessableEntity, OtherBody(path), true
	case errors.Is(err, ErrPending):
		return http.StatusConflict, Pending, true
	case errors.Is(err, ErrStoreDown):
		return http.StatusServiceUnavailable, StoreDown, true
	default:
		return 0, "", false
	}
}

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
// differs and with ErrPending while another guard is starting it, and otherwise claims the key on the store for its
// PendingLease, starts the run and keeps its id for the whole window. A start that fails lets the claim go, so a retry
// starts fresh, and a claim left by a start that crashed is taken over once its lease has passed. The lease is the
// claim's owner token: a start slower than it neither keeps its run over the claim that took the key over nor lets
// that claim go, so later calls replay the run of the guard that holds the key.
func (r *Repeats) Once(key RepeatKey, start func() (string, error)) (Answer, error) {
	unlock := r.lock(key.Scope + "\x00" + key.Key)
	defer unlock()
	window := key.Window
	if window <= 0 {
		window = RepeatWindow
	}
	lease := key.Now.Add(min(window, PendingLease))
	claim := store.Repeat{Scope: key.Scope, Key: key.Key, Digest: key.Digest, Expires: lease}
	found, claimed, err := r.store.ClaimRepeat(claim, key.Now)
	if err != nil {
		return Answer{}, fmt.Errorf("%w: claiming the repeat key: %w", ErrStoreDown, err)
	}
	if !claimed {
		return replayOf(found, key)
	}
	runID, err := start()
	if err != nil {
		return Answer{}, errors.Join(err, r.store.ForgetRepeat(key.Scope, key.Key, lease))
	}
	claim.RunID, claim.Expires = runID, key.Now.Add(window)
	kept, err := r.store.SettleRepeat(claim, lease)
	if err != nil {
		return Answer{RunID: runID}, fmt.Errorf("remembering the repeat record of %s: %w", runID, err)
	}
	if !kept {
		return Answer{RunID: runID}, ErrTakenOver
	}
	return Answer{RunID: runID}, nil
}

func replayOf(found store.Repeat, key RepeatKey) (Answer, error) {
	switch {
	case found.Digest != key.Digest:
		return Answer{}, ErrOtherBody
	case found.RunID == "":
		return Answer{}, ErrPending
	default:
		return Answer{RunID: found.RunID, Replayed: true}, nil
	}
}
