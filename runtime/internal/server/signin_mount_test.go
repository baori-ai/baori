package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/signin"
)

// fakeSignIns serves the pages it is given, and answers an owner's route with who called and whether they may.
type fakeSignIns struct {
	pages http.Handler
}

func (f fakeSignIns) Handler() http.Handler {
	return f.pages
}

func (f fakeSignIns) Owner(caller signin.Caller) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who, full := caller(r)
		_ = json.NewEncoder(w).Encode(map[string]any{"who": who, "full": full, "path": r.URL.Path})
	})
}

func TestAC7TheOwnersSignInRoutesSitBehindTheKeyAndNameAnOperatorAsFull(t *testing.T) {
	keyPath, made := keysFile(t, t.TempDir())
	s := newSiteWith(t, func(options *server.Options) {
		options.Door = &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter()}
		options.SignIns = fakeSignIns{pages: http.NotFoundHandler()}
	})
	route := signin.OwnerPrefix + "withdraw"
	for _, key := range []string{"", "not-a-key"} {
		if got := s.fetch(http.MethodPost, route, key, "{}"); got.status != http.StatusUnauthorized {
			t.Fatalf("an owner's sign-in route with %q gave %d, want 401", key, got.status)
		}
	}
	for key, want := range map[string]string{
		made.ops:    `{"full":true,"path":"/api/sign-in/withdraw","who":"key:ops"}`,
		made.desk:   `{"full":false,"path":"/api/sign-in/withdraw","who":"key:desk"}`,
		keys.DevKey: `{"full":true,"path":"/api/sign-in/withdraw","who":"dev"}`,
	} {
		if got := s.fetch(http.MethodPost, route, key, "{}"); got.status != http.StatusOK ||
			strings.TrimSpace(got.body) != want {
			t.Errorf("an owner's sign-in route gave %d %s, want %s", got.status, got.body, want)
		}
	}
}

func TestAC46TheSignInPagesAreMountedOutsideTheFrontDoorAndTakeTheirOwnForms(t *testing.T) {
	seen := []string{}
	pages := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
	})
	api := server.New(server.Options{SignIns: fakeSignIns{pages: pages}})
	for _, request := range []*http.Request{
		httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/sign-in/start?link=x", nil),
		httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/sign-in/start",
			strings.NewReader("link=x")),
	} {
		request.Host = loopHost
		request.RemoteAddr = loopPeer
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Sec-Fetch-Site", "same-origin")
		recorder := httptest.NewRecorder()
		api.Handler().ServeHTTP(recorder, request)
		if recorder.Code != http.StatusTeapot {
			t.Fatalf("%s %s gave %d: %s", request.Method, request.URL, recorder.Code, recorder.Body)
		}
	}
	if len(seen) != 2 {
		t.Fatalf("the sign-in pages saw %v", seen)
	}
	none := server.New(server.Options{})
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/sign-in/start",
		strings.NewReader("link=x"))
	request.Host, request.RemoteAddr = loopHost, loopPeer
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	none.Handler().ServeHTTP(recorder, request)
	if recorder.Code == http.StatusTeapot || recorder.Code == http.StatusOK {
		t.Fatalf("a guard with no sign-in must serve no sign-in page, got %d", recorder.Code)
	}
}
