package keystoretest_test

import (
	"context"
	"errors"
	"io/fs"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/keystoretest"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

func TestRun(t *testing.T) {
	keystoretest.Run(t, func(*testing.T) keystore.Backend { return keystore.Memory() })
}

var errDown = errors.New("the backend is down")

// failing is a backend that works until its nth call and then fails every call, so each check of the suite meets a
// backend that breaks at each of its steps.
type failing struct {
	keystore.Backend
	from int
	// once makes only the call numbered from fail, so the checks go on after it.
	once bool
	mu   sync.Mutex
	seen int
}

func (f *failing) down() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen++
	if f.once {
		return f.seen == f.from
	}
	return f.seen >= f.from
}

func (f *failing) Create(ctx context.Context, id cryptojob.KeyID, record []byte) error {
	if f.down() {
		return errDown
	}
	return f.Backend.Create(ctx, id, record)
}

func (f *failing) Append(ctx context.Context, id cryptojob.KeyID, marker []byte) error {
	if f.down() {
		return errDown
	}
	return f.Backend.Append(ctx, id, marker)
}

func (f *failing) Read(ctx context.Context, id cryptojob.KeyID) ([]byte, [][]byte, error) {
	if f.down() {
		return nil, nil, errDown
	}
	return f.Backend.Read(ctx, id)
}

func (f *failing) IDs(ctx context.Context) ([]cryptojob.KeyID, error) {
	if f.down() {
		return nil, errDown
	}
	return f.Backend.IDs(ctx)
}

// lax is a backend that breaks the add-only rule: a create replaces the record, an append makes the key, and a read of
// an unknown id finds an empty record.
type lax struct {
	mu      sync.Mutex
	records map[cryptojob.KeyID][]byte
	markers map[cryptojob.KeyID][][]byte
}

func newLax() *lax {
	return &lax{records: map[cryptojob.KeyID][]byte{}, markers: map[cryptojob.KeyID][][]byte{}}
}

func (l *lax) Create(_ context.Context, id cryptojob.KeyID, record []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records[id] = record
	return nil
}

func (l *lax) Append(_ context.Context, id cryptojob.KeyID, marker []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.markers[id] = nil
	_ = marker
	return nil
}

func (l *lax) Read(_ context.Context, id cryptojob.KeyID) ([]byte, [][]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.records[id], l.markers[id], nil
}

func (l *lax) IDs(context.Context) ([]cryptojob.KeyID, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return []cryptojob.KeyID{"s1:somebody"}, nil
}

// forgetful is a backend that loses what it is told after the record: a read gives no markers, or, once it is set to,
// no record at all for a key it was given later than the first.
type forgetful struct {
	keystore.Backend
	dropMarkers bool
	dropAfter   int
	mu          sync.Mutex
	created     int
}

func (f *forgetful) Create(ctx context.Context, id cryptojob.KeyID, record []byte) error {
	f.mu.Lock()
	f.created++
	f.mu.Unlock()
	return f.Backend.Create(ctx, id, record)
}

func (f *forgetful) Read(ctx context.Context, id cryptojob.KeyID) ([]byte, [][]byte, error) {
	record, markers, err := f.Backend.Read(ctx, id)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dropMarkers {
		markers = nil
	}
	if f.dropAfter > 0 && f.created >= f.dropAfter && err == nil {
		return nil, nil, fs.ErrNotExist
	}
	return record, markers, err
}

// lossy is a backend that takes an append and keeps nothing.
type lossy struct {
	keystore.Backend
	dropAppends bool
}

func (l lossy) Append(ctx context.Context, id cryptojob.KeyID, marker []byte) error {
	if l.dropAppends {
		return nil
	}
	return l.Backend.Append(ctx, id, marker)
}

// early is a backend that answers every record with a marker of its own, dated long ago: an announce, so every key is
// in use from the start, or a retire, so every key is retired from the start.
type early struct {
	keystore.Backend
	kind string
}

func (e early) Read(ctx context.Context, id cryptojob.KeyID) ([]byte, [][]byte, error) {
	record, markers, err := e.Backend.Read(ctx, id)
	if err != nil {
		return record, markers, err
	}
	return record, append(markers, []byte(`{"kind":"`+e.kind+`","at":"2001-01-01T00:00:00Z"}`)), nil
}

// TestAC32TheSuiteNamesABackendThatBreaksTheContract proves the suite fails a backend that breaks at any one step,
// and one that overwrites a key, makes a key from an append or lists keys it does not hold, so a passing backend is
// one that keeps the contract.
func TestAC32TheSuiteNamesABackendThatBreaksTheContract(t *testing.T) {
	for from := 1; from <= 60; from++ {
		for _, once := range []bool{false, true} {
			problems := suite.Record(t, func(r suite.T) {
				keystoretest.RunOn(r, func(suite.T) keystore.Backend {
					return &failing{Backend: keystore.Memory(), from: from, once: once}
				})
			})
			if from == 1 && len(problems) == 0 {
				t.Fatalf("a backend that is down at its first call (once %v) passed the suite", once)
			}
		}
	}
	problems := suite.Record(t, func(r suite.T) {
		keystoretest.RunOn(r, func(suite.T) keystore.Backend { return newLax() })
	})
	if len(problems) == 0 {
		t.Fatal("a backend that overwrites keys passed the suite")
	}
	for name, make := range map[string]func() keystore.Backend{
		"markers":       func() keystore.Backend { return &forgetful{Backend: keystore.Memory(), dropMarkers: true} },
		"the first key": func() keystore.Backend { return &forgetful{Backend: keystore.Memory(), dropAfter: 1} },
		"appends":       func() keystore.Backend { return lossy{Backend: keystore.Memory(), dropAppends: true} },
		"announces":     func() keystore.Backend { return early{Backend: keystore.Memory(), kind: "announce"} },
		"retires":       func() keystore.Backend { return early{Backend: keystore.Memory(), kind: "retire"} },
		"the second":    func() keystore.Backend { return &forgetful{Backend: keystore.Memory(), dropAfter: 2} },
	} {
		problems = suite.Record(t, func(r suite.T) {
			keystoretest.RunOn(r, func(suite.T) keystore.Backend { return make() })
		})
		if len(problems) == 0 {
			t.Fatalf("a backend that forgets %s passed the suite", name)
		}
	}
}

// TestNoMaterialSeesKeyMaterialInAnError proves the check fails an error that holds the material as text, and passes
// one that does not and a nil error.
func TestNoMaterialSeesKeyMaterialInAnError(t *testing.T) {
	material := keystoretest.Material(t)
	keystoretest.NoMaterial(t, nil, material)
	keystoretest.NoMaterial(t, errDown, material)
	keystoretest.NoMaterial(t, errors.New("x"), nil)
	problems := suite.Record(t, func(r suite.T) {
		keystoretest.NoMaterial(r, errors.New("the key is "+string(material)), material)
	})
	if len(problems) == 0 {
		t.Fatal("an error holding the material passed")
	}
}
