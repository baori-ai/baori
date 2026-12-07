package chain

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// @obligation AC-04
// TestAC04ARoadReplyIsNeverServedAsHTML proves a road reply whose handler named no type goes out with nosniff as plain
// text, whether the handler writes a status first or only a body, and a type the handler named is kept.
func TestAC04ARoadReplyIsNeverServedAsHTML(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"status": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("<b>x</b>"))
		},
		"body": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<b>x</b>")) },
		"typed": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		},
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		NamingPolicy(headerStore{}, handler).ServeHTTP(recorder, request)
		want := plainType
		if name == "typed" {
			want = "application/json"
		}
		if got := recorder.Header().Get("Content-Type"); got != want {
			t.Fatalf("%s: the reply went out as %q", name, got)
		}
		if recorder.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s: the reply went out without nosniff", name)
		}
	}
}
