package chain

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// headerStore is a policy store holding one policy, none, or failing to read.
type headerStore struct {
	PolicyStore
	held Signed
	err  error
}

func (s headerStore) Current() (Signed, bool, error) {
	return s.held, s.held.Digest != "", s.err
}

// @obligation UE-19
// TestUE19EveryRoadReplyNamesThePolicyInForce proves the policy and source replies carry the baori-policy-digest
// header of the policy held, whether the handler writes a status or only a body, and none while no policy is held.
func TestUE19EveryRoadReplyNamesThePolicyInForce(t *testing.T) {
	held := headerStore{held: Signed{Digest: "sha256:aa"}}
	for name, handler := range map[string]http.HandlerFunc{
		"status": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) },
		"body":   func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) },
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		NamingPolicy(held, handler).ServeHTTP(recorder, request)
		if got := recorder.Header().Get(PolicyDigestHeader); got != "sha256:aa" {
			t.Fatalf("%s: the reply named %q", name, got)
		}
		if (&naming{ResponseWriter: recorder}).Unwrap() != recorder {
			t.Fatal("the writer underneath was not given")
		}
	}
	for _, store := range []headerStore{{}, {err: errors.New("unreadable")}} {
		recorder := httptest.NewRecorder()
		NamingPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
		if _, named := recorder.Header()[PolicyDigestHeader]; named {
			t.Fatal("a reply named a policy the server does not hold")
		}
	}
}

// @obligation UE-19
// TestUE19EveryRoadReplyNamesThisServer proves every reply carries the baori-server header with this server's id, so
// baori policy:send can record which server it connected to, and none while the server has no id yet.
func TestUE19EveryRoadReplyNamesThisServer(t *testing.T) {
	id := "5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e"
	refused := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusConflict) })
	recorder := httptest.NewRecorder()
	NamingServer(func() string { return id }, refused).ServeHTTP(recorder,
		httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/", http.NoBody))
	if got := recorder.Header().Get(ServerHeader); got != id || recorder.Code != http.StatusConflict {
		t.Fatalf("the reply named %q with %d", got, recorder.Code)
	}
	for _, none := range []func() string{nil, func() string { return "" }} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/", http.NoBody)
		NamingServer(none, refused).ServeHTTP(recorder, request)
		if _, named := recorder.Header()[ServerHeader]; named {
			t.Fatal("a reply named a server id the server does not have")
		}
	}
}
