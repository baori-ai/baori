package server_test

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

var errBroken = errors.New("the store is broken")

// brokenStore fails every listing, so a test can see what the API answers then.
type brokenStore struct {
	store.Store
}

func (brokenStore) PendingApprovals() ([]store.Approval, error) { return nil, errBroken }

func (brokenStore) Approval(string) (store.Approval, error) { return store.Approval{}, errBroken }

func (brokenStore) Outbox() ([]store.Message, error) { return nil, errBroken }

func (brokenStore) Runs(string) ([]store.Run, error) { return nil, errBroken }

func noCheck(*plan.Plan) error { return nil }

func brokenAPI(t *testing.T) http.Handler {
	t.Helper()
	broken := brokenStore{Store: memory.New()}
	logger := slog.New(slog.DiscardHandler)
	e := engine.New(engine.Options{Store: broken, Worker: workertest.New(), Hub: events.NewHub(), Logger: logger})
	t.Cleanup(e.Close)
	plans := server.NewPlans(fstest.MapFS{}, noCheck)
	return server.New(server.Options{
		Entries: refundRoutes(t), Engine: e, Store: broken, Hub: events.NewHub(), Plans: plans, Logger: logger,
	}).Handler()
}

func TestAStoreFailureAnswers500WithASentence(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"approvals", http.MethodGet, "/api/approvals", ""},
		{"outbox", http.MethodGet, "/api/outbox", ""},
		{"parked", http.MethodGet, "/api/parked", ""},
		{"events", http.MethodPost, "/api/events", `{"name":"x"}`},
		{"runs", http.MethodGet, runsPath, ""},
		{"workers", http.MethodGet, "/api/workers", ""},
		{"answer", http.MethodPost, "/api/approvals/x", `{"decision":"approved","by":"s","revision":1}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(context.Background(), tc.method, tc.path, strings.NewReader(tc.body))
			r.Header.Set("Authorization", devBearer)
			r.RemoteAddr = "127.0.0.1:5000"
			r.Host = loopHost
			r.Header.Set("Content-Type", jsonType)
			w := httptest.NewRecorder()
			brokenAPI(t).ServeHTTP(w, r)
			expect(t, "status", w.Code, http.StatusInternalServerError)
			expect(t, "sentence", strings.Contains(w.Body.String(), errBroken.Error()), true)
		})
	}
}

// unreadable lists a file it cannot open, and fails to list when told to.
type unreadable struct {
	listing error
}

func (u unreadable) Open(name string) (fs.File, error) {
	if u.listing != nil {
		return nil, u.listing
	}
	if name == "." {
		return fstest.MapFS{"gone.json": {}}.Open(".")
	}
	return nil, fs.ErrNotExist
}

func TestAPlansDirectoryThatCannotBeReadIsReported(t *testing.T) {
	plans := server.NewPlans(unreadable{listing: fs.ErrNotExist}, noCheck)
	if err := plans.Reload(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %v, want the directory's error", err)
	}
	logger := slog.New(slog.DiscardHandler)
	e := engine.New(engine.Options{Store: memory.New(), Worker: workertest.New(), Hub: events.NewHub(), Logger: logger})
	defer e.Close()
	api := server.New(server.Options{
		Entries: refundRoutes(t), Engine: e, Store: memory.New(), Hub: events.NewHub(), Plans: plans, Logger: logger,
	})
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/reload", http.NoBody)
	r.Header.Set("Authorization", devBearer)
	r.Host = loopHost
	r.RemoteAddr = loopPeer
	r.Header.Set("Content-Type", jsonType)
	w := httptest.NewRecorder()
	api.Handler().ServeHTTP(w, r)
	expect(t, "status", w.Code, http.StatusInternalServerError)
}

func TestAPlanFileThatCannotBeReadIsListedWithItsReason(t *testing.T) {
	plans := server.NewPlans(unreadable{}, noCheck)
	if err := plans.Reload(); err != nil {
		t.Fatalf("reload: %v", err)
	}
	agents := plans.Agents()
	if len(agents) != 1 || agents[0].Agent != "gone" || agents[0].Refused == "" {
		t.Errorf("got %+v, want the file listed with why it was refused", agents)
	}
	if _, err := plans.Lookup("gone"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %v, want the read error", err)
	}
}

func TestOtherFilesInThePlansDirectoryAreIgnored(t *testing.T) {
	files := fstest.MapFS{"notes.txt": {Data: []byte("hi")}, "sub/x.json": {Data: []byte("{}")}}
	plans := server.NewPlans(files, noCheck)
	if err := plans.Reload(); err != nil {
		t.Fatalf("reload: %v", err)
	}
	expect(t, "agents", len(plans.Agents()), 0)
}

func TestAPayloadThatBreaksItsSchemaIsRefused(t *testing.T) {
	s := newSite(t)
	s.files["waiting.json"] = &fstest.MapFile{Data: []byte(`{"plan":1,"agent":"waiting","version":"1.0.0","steps":[` +
		`{"id":"reply","kind":"waitFor","event":"replied","within":"2d","payload":{"type":"object","required":["text"]},` +
		`"otherwise":{"action":"stop"}}]}`)}
	s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
	s.expectStatus(http.MethodPost, "/api/runs", `{"agent":"waiting","input":{}}`, http.StatusAccepted)
	s.engine.Wait()
	s.expectStatus(http.MethodPost, eventPath, `{"name":"replied","payload":{}}`, http.StatusBadRequest)
}
