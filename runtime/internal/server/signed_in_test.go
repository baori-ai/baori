package server_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// whoAnswers is a mounted route that answers with the signed-in person the server names, or "key" when the call has
// none.
func whoAnswers(s *site) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		person, ok := s.server.SignedIn(r)
		if !ok {
			_, _ = w.Write([]byte("key"))
			return
		}
		_, _ = io.WriteString(w, person.Name()) //nolint:gosec // a test route answering the signed-in name as text
	})
}

// @obligation UE-31
// TestUE31SignedInNamesTheConsolePersonAndNeverAKey proves a mounted route learns the console person a session
// signed in as, and that a call carrying an API key has no person.
func TestUE31SignedInNamesTheConsolePersonAndNeverAKey(t *testing.T) {
	s := newConsoleSite(t)
	s.server.Mount("POST /api/who", whoAnswers(s.site))
	web := httptest.NewServer(s.server.Handler())
	t.Cleanup(web.Close)
	s.url = web.URL
	header := http.Header{originHeader: {consoleOrigin}, contentType: {jsonType}}
	person := s.send(http.MethodPost, "/api/who", header, s.signIn())
	defer closeBody(person)
	body, err := io.ReadAll(person.Body)
	if err != nil || person.StatusCode != http.StatusOK || !strings.HasPrefix(string(body), shopName+"#") {
		t.Fatalf("a signed-in call answered %d %q", person.StatusCode, body)
	}
	if _, ok := s.server.SignedIn(httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/who", nil)); ok {
		t.Fatal("a call the door never saw had a person")
	}
}

// @obligation UE-31
// TestUE31SignedInHasNoPersonForAnAPIKey proves a call the door lets in by its API key is never taken for a person.
func TestUE31SignedInHasNoPersonForAnAPIKey(t *testing.T) {
	s, _, _ := routedSite(t)
	s.server.Mount("POST /api/who", whoAnswers(s))
	web := httptest.NewServer(s.server.Handler())
	t.Cleanup(web.Close)
	s.url = web.URL
	if got := s.fetch(http.MethodPost, "/api/who", s.keys.other, ""); got.status != http.StatusOK || got.body != "key" {
		t.Fatalf("a keyed call answered %d %q", got.status, got.body)
	}
}
