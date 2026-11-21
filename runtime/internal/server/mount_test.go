package server_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/stream"
)

type quietBroadcaster struct{}

func (quietBroadcaster) Name() string                                { return "quiet" }
func (quietBroadcaster) Publish(context.Context, stream.Event) error { return nil }
func (quietBroadcaster) Heartbeat(context.Context, string) error     { return nil }

func bareServer() *server.Server {
	return server.New(server.Options{
		Logger: slog.New(slog.DiscardHandler), Broadcast: quietBroadcaster{},
	})
}

func serve(handler http.Handler, method, host, path string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader("{}"))
	req.Host = host
	req.RemoteAddr = "127.0.0.1:4100"
	req.Header.Set("Content-Type", "application/json")
	for name, value := range header {
		req.Header.Set(name, value)
	}
	got := httptest.NewRecorder()
	handler.ServeHTTP(got, req)
	return got
}

const (
	mountHost = "127.0.0.1"
	frontPath = "/routed/refund"
)

func checkFrontDoor(t *testing.T, front http.Handler) {
	t.Helper()
	cases := []struct {
		name, host, path string
		header           map[string]string
		want             int
	}{
		{"a remote Host", "evil.example", frontPath, nil, http.StatusForbidden},
		{
			"another origin", mountHost, frontPath,
			map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"},
			http.StatusForbidden,
		},
		{"an /api/ path with no key", mountHost, "/api/runs", nil, http.StatusUnauthorized},
		{"a path leaving its folder", mountHost, "/a/%2e%2e/b", nil, http.StatusBadRequest},
		{"an address with no route", mountHost, frontPath, nil, http.StatusNotFound},
	}
	for _, c := range cases {
		if got := serve(front, http.MethodPost, c.host, c.path, c.header); got.Code != c.want {
			t.Errorf("FrontDoor with %s gave %d %s, want %d", c.name, got.Code, got.Body.String(), c.want)
		}
	}
}

func answering(text string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(text))
	})
}

// @obligation AC-1
// @obligation AC-4
func TestMountAndFrontDoor(t *testing.T) {
	s := bareServer()
	s.Mount("GET /egret/ping", answering("mounted"))
	s.Mount("GET /api/egret/locked", answering("should not answer"))
	handler := s.Handler()
	if got := serve(handler, http.MethodGet, mountHost, "/egret/ping", nil); got.Code != http.StatusOK ||
		got.Body.String() != "mounted" {
		t.Fatalf("the mounted handler gave %d %q", got.Code, got.Body.String())
	}
	if got := serve(handler, http.MethodGet, mountHost, "/api/egret/locked", nil); got.Code != http.StatusUnauthorized {
		t.Fatalf("a mounted /api/ route with no key gave %d, want 401 from the locked layer", got.Code)
	}
	if got := serve(handler, http.MethodGet, "evil.example", "/egret/ping", nil); got.Code != http.StatusForbidden {
		t.Fatalf("a mounted route on a remote Host gave %d, want 403 from the protect layer", got.Code)
	}
	checkFrontDoor(t, s.FrontDoor())
	twice := bareServer()
	twice.Mount("POST /egret/sync", http.NotFoundHandler())
	twice.Mount("POST /egret/sync", http.NotFoundHandler())
	defer func() {
		if recover() == nil {
			t.Fatal("Handler did not panic on a pattern mounted twice")
		}
	}()
	twice.Handler()
}
