package connector

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/mcp"
)

const (
	fakeToken  = "fake-key"
	tracker    = "tracker"
	tokenKey   = "TRACKER_TOKEN"
	headerKey  = "TRACKER_KEY"
	headerVal  = "fake-header-key"
	callMethod = "tools/call"

	searchListing = `{"name":"search_issues","description":"Finds.","inputSchema":{"type":"object"}}`
)

// server is a small MCP server on loopback, reached as localhost. It keeps the headers of every request.
type server struct {
	mu      sync.Mutex
	headers []http.Header
	calls   int
	answer  string
	fail    string
	status  int
	address string
	tools   string
	down    bool
}

func (s *server) serve(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	var message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
	}
	_ = json.Unmarshal(data, &message)
	s.mu.Lock()
	s.headers = append(s.headers, r.Header.Clone())
	if message.Method == callMethod {
		s.calls++
	}
	answer, fail, status, tools, down := s.answer, s.fail, s.status, s.tools, s.down
	s.mu.Unlock()
	if down {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	if tools == "" {
		tools = searchListing
	}
	if message.Method == callMethod && status != 0 {
		w.WriteHeader(status)
		return
	}
	if message.Method == callMethod && fail != "" {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(message.ID) + `,"error":` + fail + `}`))
		return
	}
	body := map[string]string{
		"initialize": `{"protocolVersion":"` + mcp.ProtocolVersion + `"}`,
		"tools/list": `{"tools":[` + tools + `]}`,
		callMethod:   answer,
	}[message.Method]
	if body == "" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(message.ID) + `,"result":` + body + `}`))
}

func newServer(t *testing.T) *server {
	t.Helper()
	s := &server{answer: `{"structuredContent":{"issues":[]}}`}
	listening := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(listening.Close)
	s.address = strings.Replace(listening.URL, "127.0.0.1", "localhost", 1) + "/mcp"
	return s
}

func tableOf(address string, hosts ...string) *connections.Table {
	settings := map[string]any{"url": address, "headers": map[string]any{"X-Region": "eu", "X-Count": 7}}
	env := []connections.EnvKey{{Setting: "token", Key: tokenKey}, {Setting: "headers.X-Api-Key", Key: headerKey}}
	return &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		tracker: {Driver: connections.DriverMCP, Settings: settings, Env: env, Hosts: hosts},
		"shop":  {Driver: "fakes"},
	}}
}

func envOf(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func set() func(string) string {
	return envOf(map[string]string{tokenKey: fakeToken, headerKey: headerVal})
}

func TestAClientSendsTheTokenAndHeadersFromTheEnvironmentAndTheFile(t *testing.T) {
	s := newServer(t)
	built, err := NewClient(Source{
		Fence: testFence(), Table: tableOf(s.address, "localhost"), Env: set(),
	}, tracker)
	if err != nil {
		t.Fatalf("got %v, want a client", err)
	}
	listing, err := built.List(context.Background())
	if err != nil || len(listing.Tools) != 1 {
		t.Fatalf("got %+v and %v, want the one tool", listing, err)
	}
	got := s.headers[0]
	if got.Get("Authorization") != "Bearer "+fakeToken || got.Get("X-Api-Key") != headerVal {
		t.Errorf("got %v, want the token and the secret header from the environment", got)
	}
	if got.Get("X-Region") != "eu" || got.Get("X-Count") != "" {
		t.Errorf("got %v, want the plain text header from the file and no other", got)
	}
}

func TestAKeyThatIsNotSetIsNamedByItsNameOnly(t *testing.T) {
	s := newServer(t)
	env := envOf(map[string]string{headerKey: headerVal})
	source := Source{Fence: testFence(), Table: tableOf(s.address, "localhost"), Env: env}

	_, err := NewClient(source, tracker)
	if !errors.Is(err, ErrNoKey) || !strings.Contains(err.Error(), "connection tracker needs TRACKER_TOKEN") {
		t.Errorf("got %v, want the missing key named", err)
	}
	if len(s.headers) != 0 {
		t.Errorf("the server got %d requests before the key was set, want none", len(s.headers))
	}
}

func TestOnlyAnMcpConnectionOfTheFileGetsAClient(t *testing.T) {
	cases := map[string]Source{
		"shop":    {Table: tableOf("https://mcp.tracker.example/mcp"), Env: set()},
		"missing": {Table: tableOf("https://mcp.tracker.example/mcp"), Env: set()},
		tracker:   {Env: set()},
	}
	for name, source := range cases {
		if _, err := NewClient(source, name); !errors.Is(err, ErrUnknown) {
			t.Errorf("%s: got %v, want ErrUnknown", name, err)
		}
	}
}

func TestInv2TheTokenLeavesOnlyForAHostTheConnectionLists(t *testing.T) {
	s := newServer(t)
	built, err := NewClient(Source{
		Fence: testFence(), Table: tableOf(s.address, "mcp.tracker.example"), Env: set(),
	}, tracker)
	if err != nil {
		t.Fatalf("got %v", err)
	}
	_, err = built.List(context.Background())
	if !errors.Is(err, connections.ErrHostRefused) {
		t.Errorf("got %v, want the host refused", err)
	}
	if len(s.headers) != 0 {
		t.Errorf("the server got %d requests, want none", len(s.headers))
	}
}

func testFence() connections.Fence {
	return connections.OpenLoopbackForTests(connections.Fence{})
}
