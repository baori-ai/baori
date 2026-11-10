package client

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

const (
	fakeToken  = "fake-key"
	tracker    = "tracker"
	oldVersion = "2024-11-05"
	address    = "https://mcp.tracker.example/mcp"
	keyTools   = "tools"
	keyNext    = "nextCursor"
)

type call struct {
	Method  string
	Params  json.RawMessage
	Error   *rpcError
	Session string
	Version string
	Auth    string
	Region  string
}

// fakeServer is an MCP server on loopback. It records every message and answers each method through a handler a
// test may replace.
type fakeServer struct {
	mu       sync.Mutex
	calls    []call
	version  string
	handlers map[string]func(w http.ResponseWriter, id json.RawMessage, params json.RawMessage)
	server   *httptest.Server
}

func result(w http.ResponseWriter, id json.RawMessage, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": value})
}

func failure(w http.ResponseWriter, id json.RawMessage, code int) {
	w.Header().Set("Content-Type", "application/json")
	body := map[string]any{"code": code, "message": "server text that must not be echoed"}
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": id, "error": body})
}

func events(w http.ResponseWriter, messages ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, message := range messages {
		_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", message)
	}
}

func answerOf(id json.RawMessage, value string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":%s}`, id, value)
}

func (f *fakeServer) serve(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	var message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
		Error  *rpcError       `json:"error"`
	}
	_ = json.Unmarshal(data, &message)
	f.mu.Lock()
	f.calls = append(f.calls, call{
		Method: message.Method, Params: message.Params, Error: message.Error,
		Session: r.Header.Get(headerSession), Version: r.Header.Get(headerProtocol),
		Auth: r.Header.Get("Authorization"), Region: r.Header.Get("X-Region"),
	})
	handler := f.handlers[message.Method]
	f.mu.Unlock()
	if handler == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	handler(w, message.ID, message.Params)
}

func newServer(t *testing.T) *fakeServer {
	t.Helper()
	f := &fakeServer{version: mcpVersion()}
	f.handlers = map[string]func(http.ResponseWriter, json.RawMessage, json.RawMessage){
		methodInitialize: func(w http.ResponseWriter, id, _ json.RawMessage) {
			w.Header().Set(headerSession, "session-1")
			result(w, id, map[string]any{"protocolVersion": f.version, "capabilities": map[string]any{}})
		},
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeServer) on(method string, handler func(http.ResponseWriter, json.RawMessage, json.RawMessage)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.handlers[method] = handler
}

func (f *fakeServer) seen(method string) []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []call
	for _, one := range f.calls {
		if one.Method == method {
			found = append(found, one)
		}
	}
	return found
}

func (f *fakeServer) client() *Client {
	return New(Options{
		Connection: tracker, URL: f.server.URL + "/mcp", Token: fakeToken,
		Headers: map[string]string{"X-Region": "eu"},
	})
}

func tool(name string) map[string]any {
	schema := map[string]any{"type": "object"}
	return map[string]any{"name": name, "description": "Does " + name + ".", "inputSchema": schema}
}

func (f *fakeServer) lists(given ...map[string]any) {
	tools := append([]map[string]any{}, given...)
	f.on(methodList, func(w http.ResponseWriter, id, _ json.RawMessage) {
		result(w, id, map[string]any{keyTools: tools})
	})
}
