package mcp_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/mcp"
)

func serve(t *testing.T, backend mcp.Backend, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", strings.NewReader(body))
	w := httptest.NewRecorder()
	mcp.Handler(backend, "9.9.9")(w, r)
	return w
}

func stub() mcp.Backend {
	return mcp.Backend{
		List: func(http.ResponseWriter, *http.Request) ([]mcp.Tool, bool) { return nil, true },
		Start: func(_ http.ResponseWriter, _ *http.Request, name string, _ any) (string, bool) {
			return "run_" + name, true
		},
	}
}

func TestFR56TheMethodsAnswerPlainJSONRPC(t *testing.T) {
	cases := []struct{ body, want string }{
		{`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`, `"protocolVersion":"2025-06-18"`},
		{`{"jsonrpc":"2.0","id":2,"method":"ping"}`, `"result":{}`},
		{`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`, `"tools":[]`},
		{`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"refund"}}`, `run_refund`},
		{`{"jsonrpc":"2.0","id":5,"method":"resources/list"}`, `-32601`},
		{`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{}}`, `-32602`},
		{`{"jsonrpc":"1.0","id":7,"method":"ping"}`, `-32600`},
		{`not json`, `-32700`},
	}
	for _, c := range cases {
		got := serve(t, stub(), c.body)
		if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), c.want) {
			t.Errorf("%s: got %d %s, want %s", c.body, got.Code, got.Body.String(), c.want)
		}
	}
	note := serve(t, stub(), `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if note.Code != http.StatusAccepted || note.Body.Len() != 0 {
		t.Errorf("got %d %q for a notification, want 202 and no body", note.Code, note.Body.String())
	}
}

func TestABodyPastTheLimitIsAParseError(t *testing.T) {
	got := serve(t, stub(), strings.Repeat(" ", 1<<21))
	if !strings.Contains(got.Body.String(), "-32700") || !strings.Contains(got.Body.String(), `"id":null`) {
		t.Errorf("got %s, want a parse error with a null id", got.Body.String())
	}
}

func TestARefusedBackendWritesNothingMore(t *testing.T) {
	refusing := mcp.Backend{
		List: func(w http.ResponseWriter, _ *http.Request) ([]mcp.Tool, bool) {
			w.WriteHeader(http.StatusUnauthorized)
			return nil, false
		},
		Start: func(w http.ResponseWriter, _ *http.Request, _ string, _ any) (string, bool) {
			w.WriteHeader(http.StatusForbidden)
			return "", false
		},
	}
	if got := serve(t, refusing, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); got.Code != 401 {
		t.Errorf("got %d, want 401", got.Code)
	}
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{}}}`
	if got := serve(t, refusing, call); got.Code != 403 {
		t.Errorf("got %d, want 403", got.Code)
	}
}
