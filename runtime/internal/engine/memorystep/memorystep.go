// Package memorystep runs a memory line for the engine: recall, remember or forget. The worker only maps what .about
// and .with read; every memory rule is applied here in the guard, and a driver only stores.
package memorystep

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// conflicts is how many times a remember merges again when another writer won the version.
const conflicts = 3

// ErrStore marks a memory store that did not answer. The engine retries it like any step, then fails the run unless
// the line says .orContinue().
var ErrStore = errors.New("the memory store did not answer")

// ErrNoStore marks a guard that has no memory store to run a memory line on.
var ErrNoStore = errors.New("this guard has no memory store")

// LiveStoreLater is why a memory line fails in live mode, which has no store until run 2 brings the live drivers.
const LiveStoreLater = "live mode has no memory store yet, the live store arrives in run 2 of memory and knowledge; " +
	"run in fakes mode until then"

// Store is the memory the guard keeps: the driver and its name, the key that digests subjects, the sealer of personal
// fields, whether the driver is a real store, whether it is durable, and why there is no driver when there is none. A
// fakes, replay or test run never writes a real store (rule 11).
type Store struct {
	Driver   wire.Driver
	Name     string
	Key      []byte
	Sealer   *memory.Sealer
	Real     bool
	Durable  bool
	NoDriver string

	mu     sync.Mutex
	seeded map[string]bool
	swept  time.Time
}

// SubjectKey is the key subject ids are digested under, so a digest in an event matches the key of the record. A
// guard with no memory store has none.
func (s *Store) SubjectKey() []byte {
	if s == nil {
		return nil
	}
	return s.Key
}

// why is the sentence of a guard with no memory driver.
func (s *Store) why() string {
	if s == nil || s.NoDriver == "" {
		return "configure a memory driver or run in fakes mode"
	}
	return s.NoDriver
}

// Missing is the refusal of a guard with no memory driver, or nil when it has one.
func (s *Store) Missing() error {
	if s != nil && s.Driver != nil {
		return nil
	}
	return fmt.Errorf("%w; %s", ErrNoStore, s.why())
}

// Sweep removes the records past their date at now, so a running guard applies keepDays. It scans the store at most
// once each sweepEvery of the store, however often the engine's expiry clock calls it. A guard with no
// memory driver has nothing to sweep.
func (s *Store) Sweep(ctx context.Context, now time.Time) error {
	if s == nil || s.Driver == nil || !s.sweepDue(now) {
		return nil
	}
	_, err := memory.Sweep(ctx, s.Driver, memory.DefaultTenant, now)
	return err
}

// sweepDue says whether a scan is due at now, and marks it taken when it is.
func (s *Store) sweepDue(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.swept.IsZero() && now.Before(s.swept.Add(s.sweepEvery())) {
		return false
	}
	s.swept = now
	return true
}

// sweepEvery is the least time between two scans of the store: memory.DurableSweepEvery for a durable store and
// memory.SweepEvery otherwise.
func (s *Store) sweepEvery() time.Duration {
	if s.Durable {
		return memory.DurableSweepEvery
	}
	return memory.SweepEvery
}

// Unsealable refuses a memory step in live mode when its shape keeps personal fields and the guard has no key to seal
// them with, naming the variable that holds the key. It fails closed: a shape the guard cannot read is refused, since
// the guard cannot tell whether it keeps personal fields.
func Unsealable(store *Store, path string, step *plan.Step) error {
	shape, err := memory.ShapeOf(shapeText(step))
	if err != nil {
		return fmt.Errorf("step %s uses %s, whose memory shape the guard cannot read, so it cannot tell whether the "+
			"memory keeps personal fields; build the plan again with baori build and start the guard again: %w",
			path, step.Memory, err)
	}
	if (store != nil && store.Sealer != nil) || len(shape.Personal) == 0 {
		return nil
	}
	return fmt.Errorf("step %s uses %s, which keeps personal fields, and live mode seals them with %s, which is not "+
		"set; set %s to 32 random bytes as 64 hex digits and start the guard again", path, step.Memory,
		memory.KeyEnv, memory.KeyEnv)
}

// Line is one memory line as the worker mapped it: the subject .about gave and whether it read anything untrusted,
// the fields .with gave and those it read from untrusted input, who writes, and the operation id of a remember.
type Line struct {
	Step             *plan.Step
	Subject          any
	SubjectUntrusted bool
	SubjectReads     []string
	With             map[string]any
	Untrusted        []string
	Writer           memory.Writer
	Op               string
}

// Outcome is what a memory line gives the run: the output, the fields of it that are untrusted, and the event with its
// value.
type Outcome struct {
	Output          map[string]any
	UntrustedFields []string
	Event           string
	Value           map[string]any
}

// line is a memory line ready to run: its shape and the key of its record.
type line struct {
	Line
	shape memory.Shape
	key   wire.Key
}

// Run runs one memory line.
func Run(ctx context.Context, store *Store, given Line) (Outcome, error) {
	if store == nil || store.Driver == nil {
		return Outcome{}, fmt.Errorf("%w: %s cannot %s; %s", ErrNoStore, given.Step.Memory, given.Step.Verb,
			store.why())
	}
	ready, err := prepared(store, given)
	if err != nil {
		return Outcome{}, err
	}
	switch given.Step.Verb {
	case plan.VerbRemember:
		return store.remember(ctx, ready)
	case plan.VerbForget:
		return store.forget(ctx, ready)
	default:
		return store.recall(ctx, ready)
	}
}

func prepared(store *Store, given Line) (line, error) {
	s := given.Step
	shape, err := memory.ShapeOf(shapeText(s))
	if err != nil {
		return line{}, err
	}
	shape.MaxKb = s.MaxKb
	digest, err := subjectDigest(store, given)
	if err != nil {
		return line{}, err
	}
	return line{Line: given, shape: shape, key: memory.KeyOf(s.Memory, s.SubjectKind, digest)}, nil
}

// subjectDigest is the digest a line's record is kept under: NoSubject for a memory with no subject, else the digest of
// the trusted subject id under the store's key.
func subjectDigest(store *Store, given Line) (string, error) {
	s := given.Step
	if s.SubjectKind == "" {
		return memory.NoSubject, nil
	}
	if given.SubjectUntrusted {
		return "", memory.UntrustedSubject(s.Memory, given.SubjectReads)
	}
	id, err := memory.SubjectOf(s.Memory, given.Subject)
	if err != nil {
		return "", err
	}
	return memory.Digest(store.Key, s.SubjectKind, id)
}

func shapeText(s *plan.Step) []byte {
	if len(s.Shape) == 0 {
		return []byte(`{}`)
	}
	return s.Shape
}

// read gets a record and opens its personal fields. A field sealed under another key fails the line. A record past its
// date is absent, though it keeps its version so a remember replaces it.
func (s *Store) read(ctx context.Context, l line) (wire.Record, bool, error) {
	record, found, err := s.Driver.Get(ctx, l.key)
	if err != nil {
		return wire.Record{}, false, fmt.Errorf("%w: %s: %w", ErrStore, l.Step.Memory, err)
	}
	if found && memory.Expired(record, l.Writer.Now) {
		return wire.Record{Key: record.Key, Version: record.Version}, false, nil
	}
	if !found || len(record.Body.Envelope.Sealed) == 0 {
		return record, found, nil
	}
	if s.Sealer == nil {
		return wire.Record{}, false, fmt.Errorf("%w: %s holds sealed fields and the guard has no key", memory.ErrKey,
			l.Step.Memory)
	}
	record.Body, err = s.Sealer.Open(record.Body, l.key)
	return record, found, err
}

func (s *Store) recall(ctx context.Context, l line) (Outcome, error) {
	record, found, err := s.read(ctx, l)
	if err != nil {
		return Outcome{}, err
	}
	fields := memory.Recall(record.Body, found, l.shape)
	untrusted := memory.Untrusted(record.Body, found)
	value := s.value(l, sortedNames(fields))
	if len(untrusted) > 0 {
		value["untrusted"] = untrusted
	}
	if !found {
		value["defaults"] = true
	} else {
		value["lastWritten"] = record.Body.Envelope.Written
	}
	return Outcome{Output: fields, UntrustedFields: untrusted, Event: eventRecalled, Value: value}, nil
}

func (s *Store) forget(ctx context.Context, l line) (Outcome, error) {
	if _, err := s.Driver.Delete(ctx, l.key); err != nil {
		return Outcome{}, fmt.Errorf("%w: %s: %w", ErrStore, l.Step.Memory, err)
	}
	return Outcome{Output: map[string]any{}, Event: eventForgotten, Value: s.value(l, []string{})}, nil
}

func sortedNames(fields map[string]any) []string {
	return slices.Sorted(maps.Keys(fields))
}
