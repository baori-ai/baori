package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/server"
)

func TestAC46TheSignInPagesAreMountedOutsideTheFrontDoorAndTakeTheirOwnForms(t *testing.T) {
	seen := []string{}
	pages := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
	})
	api := server.New(server.Options{SignIns: pages})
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
