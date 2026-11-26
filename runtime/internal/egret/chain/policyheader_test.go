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
		NamingPolicy(held, handler).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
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
		})).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
		if _, named := recorder.Header()[PolicyDigestHeader]; named {
			t.Fatal("a reply named a policy the server does not hold")
		}
	}
}
