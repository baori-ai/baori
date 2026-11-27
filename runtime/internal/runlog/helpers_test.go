package runlog

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// start is the fixed time every run log test starts from.
var start = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // a fixed test clock

const (
	traceA   = "0123456789abcdef0123456789abcdef"
	secretA  = "sk_live_TOPSECRETVALUE" //nolint:gosec // a made-up secret the tests withhold
	quotedSc = `pa"ss\word`
	envProd  = "production"
	envStage = "staging"
	fieldEnv = "dsseEnvelope"
	fieldMT  = "mediaType"
	runOne   = "run-1"
)

// moving is a clock a test sets.
type moving struct {
	mu sync.Mutex
	at time.Time
}

func (m *moving) Now() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.at
}

func (m *moving) set(at time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.at = at
}

// Sleep ends the loop at once, so Every sweeps exactly once.
func (m *moving) Sleep(context.Context, time.Duration) error { return errors.New("stop") }

func newStore(t *testing.T) (*Store, *moving) {
	t.Helper()
	clock := &moving{at: start}
	return &Store{Dir: t.TempDir(), Now: clock.Now}, clock
}

func writerFor(store *Store, environment string) *Writer {
	return &Writer{Store: store, Environment: environment, Secrets: func() []string { return []string{secretA, quotedSc} }}
}

func record(t *testing.T, w *Writer, runID string, started time.Time, step Step) {
	t.Helper()
	if err := w.Record(runID, started, step); err != nil {
		t.Fatal(err)
	}
}

func readAll(t *testing.T, s *Store, environment string) contract.RunLog {
	t.Helper()
	got, err := s.Read(Query{Environment: environment, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// shapedLog fails the test when a run-log answer does not meet run-log.json.
func shapedLog(t *testing.T, answer contract.RunLog) {
	t.Helper()
	raw, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	c, err := checker()
	if err != nil {
		t.Fatal(err)
	}
	checkerMu.Lock()
	defer checkerMu.Unlock()
	if err := c.CheckBytes("run-log", "", raw); err != nil {
		t.Fatalf("the answer does not meet run-log.json: %v\n%s", err, raw)
	}
}

func holds(t *testing.T, answer contract.RunLog, text string) bool {
	t.Helper()
	raw, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(string(raw), text)
}
