package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/server/waking"
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	recallPlan = `{"plan":1,"agent":"waited","version":"1.0.0","output":{"type":"object"},` +
		`"input":{"type":"object","properties":{"customerId":{"type":"string"}},"required":["customerId"]},` +
		`"memory":["customer-notes:read"],"steps":[` +
		`{"id":"notes","kind":"memory","memory":"customer-notes","verb":"recall","subjectKind":"customer",` +
		`"aboutReads":["input.customerId"],"reads":["input.customerId"],"fields":["contacts"],` +
		`"shape":{"type":"object","properties":{"contacts":{"default":7,"type":"number"}},"required":["contacts"],` +
		`"additionalProperties":false},"keepDays":365,"maxKb":2,"purpose":"Knows a returning customer."}]}`
	resumingBody = `{"__type":"com.amazon.rds#DatabaseResumingException","message":"resuming"}`
)

// jumpClock is a clock that moves only when somebody sleeps on it, so a resume of seconds takes no real time.
type jumpClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *jumpClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *jumpClock) Sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	return nil
}

// sleepingSite is a guard whose run database is paused and takes resume to wake, counted from the first call to it.
type sleepingSite struct {
	*site
	clock *jumpClock
	key   string
	looks atomic.Int64
}

func newSleepingSite(t *testing.T, resume time.Duration) *sleepingSite {
	t.Helper()
	s := &sleepingSite{clock: &jumpClock{now: time.UnixMilli(1793714400000)}, key: freshKey()}
	var first sync.Once
	var awakeAt time.Time
	cluster := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.looks.Add(1)
		first.Do(func() { awakeAt = s.clock.Now().Add(resume) })
		if s.clock.Now().Before(awakeAt) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(resumingBody))
			return
		}
		_, _ = w.Write([]byte(`{"numberOfRecordsUpdated":0}`))
	}))
	t.Cleanup(cluster.Close)
	store := dataapi.NewConnector(dataapi.Config{
		Endpoint: cluster.URL, Region: "eu-west-3", ResourceARN: "arn:cluster", SecretARN: "arn:secret", Database: "shop",
		Clock: s.clock, Env: func(string) string { return "local" },
	})
	routes, keyPath := writtenRoutes(t, waitedRoutes, s.key)
	s.site = newSiteWith(t, func(options *server.Options) {
		options.Entries, options.Clock, options.Awake = routes, s.clock, store.Awake
		options.Door = &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter()}
	})
	s.files["waited.json"] = &fstest.MapFile{Data: []byte(recallPlan)}
	s.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	s.stub.On("notes", workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
		return wire.MapResponse{Input: aboutID, Reads: []string{"input.customerId"}}, nil
	}})
	s.stub.On("", workertestOutput(map[string]any{answerField: 42.0}))
	return s
}

func (s *sleepingSite) recall() (answer, time.Duration) {
	began := s.clock.Now()
	got := s.call(waitedPath, s.key, `{"customerId":"c-42"}`)
	return got, s.clock.Now().Sub(began)
}

func (s *sleepingSite) runs() int {
	s.t.Helper()
	found, err := s.store.Runs("")
	if err != nil {
		s.t.Fatal(err)
	}
	return len(found)
}

// @obligation AC-141
// Covers AC-141
func TestAC141ARecallIsAnsweredWhenTheDatabaseWakesIn15Point9Seconds(t *testing.T) {
	s := newSleepingSite(t, 15900*time.Millisecond)
	got, took := s.recall()
	if got.status != http.StatusAccepted || took > 17*time.Second {
		t.Fatalf("after %v the caller read %d %s", took, got.status, got.body)
	}
	s.recalled(got)
	if s.runs() != 1 {
		t.Fatalf("one call recorded %d runs", s.runs())
	}
}

// @obligation AC-141
// Covers AC-141
func TestAC141ADatabaseThatNeeds32Point7SecondsIsNamedBy25AndTheRetryRecallsWithNothingRecordedTwice(t *testing.T) {
	s := newSleepingSite(t, 32700*time.Millisecond)
	got, took := s.recall()
	if got.status != http.StatusServiceUnavailable || took > 25*time.Second {
		t.Fatalf("after %v the caller read %d %s", took, got.status, got.body)
	}
	var named struct {
		Error string `json:"error"`
		Rule  string `json:"rule"`
	}
	if json.Unmarshal([]byte(got.body), &named) != nil || named.Rule != waking.Rule || named.Error != waking.Sentence ||
		got.header.Get("Retry-After") != "10" {
		t.Fatalf("the answer is not the named one: %s, retry after %q", got.body, got.header.Get("Retry-After"))
	}
	if s.runs() != 0 {
		t.Fatalf("the refused call recorded %d runs", s.runs())
	}
	_ = s.clock.Sleep(t.Context(), waking.RetryAfter)
	again, _ := s.recall()
	if again.status != http.StatusAccepted {
		t.Fatalf("the retry read %d %s", again.status, again.body)
	}
	s.recalled(again)
	if s.runs() != 1 {
		t.Fatalf("the call and its retry recorded %d runs", s.runs())
	}
}

// @obligation AC-141
// Covers AC-141
func TestAC141ACallThatIsNotAdmittedNeverWakesTheDatabaseAndTheControlsNeverWaitForIt(t *testing.T) {
	s := newSleepingSite(t, time.Hour)
	if got := s.call(waitedPath, "wrong", `{}`); got.status != http.StatusUnauthorized {
		t.Fatalf("a wrong key read %d", got.status)
	}
	s.expectStatus(http.MethodGet, "/api/agents", "", http.StatusOK)
	if s.looks.Load() != 0 {
		t.Fatalf("the database was asked %d times", s.looks.Load())
	}
	s.expectStatus(http.MethodGet, "/api/runs", "", http.StatusServiceUnavailable)
	if waking.Reads("/api/controls/stop") || !waking.Reads("/api/approvals") {
		t.Error("a control waits for the database, or an approval does not")
	}
}

// @obligation AC-141
// Covers AC-141
func TestAC141TimeSpentWakingCountsAgainstTheTimeACallerWaits(t *testing.T) {
	now := time.UnixMilli(1793714400000)
	var left, late time.Duration
	handler := waking.Arrived(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		left = waking.Left(r.Context(), now.Add(16*time.Second), 25*time.Second)
		late = waking.Left(r.Context(), now.Add(time.Minute), 25*time.Second)
	}), func() time.Time { return now })
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if left != 9*time.Second || late != time.Second ||
		waking.Left(t.Context(), now, 25*time.Second) != 25*time.Second {
		t.Fatalf("left %v and %v", left, late)
	}
}

// recalled waits until the run an answer started ended with the recalled notes.
func (s *sleepingSite) recalled(started answer) {
	s.t.Helper()
	var run struct {
		RunID string `json:"runId"`
	}
	if json.Unmarshal([]byte(started.body), &run) != nil {
		s.t.Fatalf("no run id in %s", started.body)
	}
	s.engine.Wait()
	held, steps, err := s.store.LoadRun(run.RunID)
	if err != nil || held.Status != "completed" {
		s.t.Fatalf("the run ended %s with %+v, %v", held.Status, steps, err)
	}
	if len(steps) != 1 || fmt.Sprint(steps[0].Output) != "map[contacts:7]" {
		s.t.Fatalf("the recall gave %+v", steps)
	}
}

// writtenRoutes writes the routes and a key file whose one key may run the waited agent.
func writtenRoutes(t *testing.T, routes, key string) (*entries.Source, string) {
	t.Helper()
	folder := t.TempDir()
	path, keyPath := filepath.Join(folder, "entries.json"), filepath.Join(folder, "keys.json")
	line := `{"name":"caller","hash":"` + keys.Hash(key) + `","permissions":["waited:run"]}`
	if os.WriteFile(path, []byte(routes), 0o600) != nil ||
		os.WriteFile(keyPath, []byte(`{"keys":[`+line+`]}`), 0o600) != nil {
		t.Fatal("writing the fixtures")
	}
	source := entries.NewSource(path)
	table, err := source.Read()
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
	return source, keyPath
}
