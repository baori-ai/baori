package refs_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/refs"
)

func bigBody() json.RawMessage {
	return json.RawMessage(`{"type":"STEP_FINISHED","output":"` + strings.Repeat("y", stream.MaxInline) + `"}`)
}

func get(t *testing.T, h http.Handler, path, who string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(refs.Pattern, h)
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, http.NoBody)
	r.Header.Set("X-Who", who)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func ownerOnly(r *http.Request, runID string) bool {
	return r.Header.Get("X-Who") == "owner" && runID == "run-1"
}

// @obligation AC-77
func TestRefFetchChecksPermission(t *testing.T) {
	store := refs.New(0)
	reduced, err := stream.Reduce("run-1", 3, bigBody(), store)
	if err != nil {
		t.Fatal(err)
	}
	var shape struct {
		Ref stream.Reference `json:"ref"`
	}
	if err := json.Unmarshal(reduced, &shape); err != nil || shape.Ref.Href == "" {
		t.Fatalf("no reference in %s", reduced)
	}
	h := refs.Handler(store, ownerOnly)
	if w := get(t, h, shape.Ref.Href, "owner"); w.Code != http.StatusOK || w.Body.String() != string(bigBody()) ||
		w.Header().Get("Content-Type") != stream.RefMediaType {
		t.Fatalf("the owner got %d", w.Code)
	}
	expectRefusals(t, h, store, shape.Ref.Href)
}

func expectRefusals(t *testing.T, h http.Handler, store *refs.Store, href string) {
	t.Helper()
	if w := get(t, h, href, "stranger"); w.Code != http.StatusForbidden {
		t.Fatalf("a caller without permission got %d", w.Code)
	}
	if w := get(t, refs.Handler(store, nil), href, "owner"); w.Code != http.StatusForbidden {
		t.Fatalf("a handler with no check served %d", w.Code)
	}
	if w := get(t, h, "/api/runs/run-1/refs/"+strings.Repeat("0", 64), "owner"); w.Code != http.StatusNotFound {
		t.Fatalf("a missing reference got %d", w.Code)
	}
	if w := get(t, h, "/api/runs/run-1/refs/NOTHEX", "owner"); w.Code != http.StatusBadRequest {
		t.Fatalf("a bad digest got %d", w.Code)
	}
}

func TestTheStoreForgetsTheOldestPastItsBytes(t *testing.T) {
	store := refs.New(10)
	for _, put := range []struct{ sum, body string }{{"a", "123456"}, {"a", "123456"}, {"b", "123456"}} {
		if err := store.PutRef("r", 1, put.sum, []byte(put.body)); err != nil {
			t.Fatal(err)
		}
	}
	if _, found := store.Ref("r", "a"); found {
		t.Fatal("the oldest body was kept past the bytes")
	}
	if body, found := store.Ref("r", "b"); !found || string(body) != "123456" {
		t.Fatal("the newest body was forgotten")
	}
}
