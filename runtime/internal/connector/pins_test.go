package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/mcp/client"
)

const (
	searchName = "search_issues"
	finds      = "Finds."
	shop       = "shop"
	notes      = "notes"
	searchHash = "sha256:aa2c4f1e7bce993b318f4cae119ad50ce5928837065383aac53fa50bb1f7cccf"
	accept     = "baori connections:accept tracker"
)

func pinnedTable(trackerAddress, notesAddress string) *connections.Table {
	env := []connections.EnvKey{{Setting: "token", Key: tokenKey}, {Setting: "headers.X-Api-Key", Key: headerKey}}
	return &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		tracker: {
			Driver: connections.DriverMCP, Settings: map[string]any{settingURL: trackerAddress}, Env: env,
			Hosts: []string{localhost},
		},
		notes: {
			Driver: connections.DriverMCP, Settings: map[string]any{settingURL: notesAddress}, Env: env,
			Hosts: []string{localhost},
		},
	}}
}

func pinnedTool(connection, hash string) connections.Tool {
	return connections.Tool{
		Connection: connection, Source: connections.SourceMCP, Access: "write", Name: searchName,
		Description: finds, Input: json.RawMessage(`{"type":"object"}`), Output: json.RawMessage(textOutput),
		Hash: hash,
	}
}

func pinsOf(trackerHash string) *connections.Tools {
	return &connections.Tools{Format: connections.ToolsFormat, Tools: map[string]connections.Tool{
		"tracker/search-issues": pinnedTool(tracker, trackerHash),
		"notes/search-issues":   pinnedTool(notes, searchHash),
		"shop/orders":           {Connection: shop, Source: connections.SourceOpenAPI, Hash: "sha256:other"},
	}}
}

type started struct {
	tracker, notes *server
	callers        *Callers
	log            *bytes.Buffer
}

func startPinned(t *testing.T, trackerHash string, change func(*server)) started {
	t.Helper()
	s := started{tracker: newServer(t), notes: newServer(t), log: &bytes.Buffer{}}
	s.tracker.answer = `{"content":[{"type":"text","text":"found"}]}`
	s.notes.answer = s.tracker.answer
	change(s.tracker)
	logger := slog.New(slog.NewTextHandler(s.log, nil))
	source := Source{
		Fence: testFence(), Table: pinnedTable(s.tracker.address, s.notes.address), Env: set(), Logger: logger,
	}
	s.callers = Pinned(context.Background(), source, pinsOf(trackerHash))
	return s
}

func calls(t *testing.T, s started, connection string) error {
	t.Helper()
	_, err := s.callers.Call(context.Background(), pinnedTool(connection, searchHash), nil)
	return err
}

func TestTD01M75EVDNAToolHashMatchesTheBuildsToolHash(t *testing.T) {
	cases := map[string]client.Tool{
		searchHash: {Name: searchName, Description: finds, InputSchema: json.RawMessage(`{"type":"object"}`)},
		"sha256:7848440a5ced7aa221b7b15136a3024dcfaf158ac844c0ee8816e6ea5aefb210": {
			Name: "a<b", Description: "Finds & keeps.", OutputSchema: json.RawMessage(`{"type":"object"}`),
			InputSchema: json.RawMessage(`{"properties":{"q":{"type":"string"}},"required":["q"],"type":"object"}`),
		},
	}
	for want, tool := range cases {
		if got, err := ToolHash(tool); err != nil || got != want {
			t.Errorf("%s: got %s and %v, want %s, the hash the build gives", tool.Name, got, err, want)
		}
	}
	if _, err := ToolHash(client.Tool{InputSchema: json.RawMessage(`{`)}); err == nil {
		t.Error("a schema that is not JSON must give no hash")
	}
}

func TestTD01M75EVDNAAc21AServerWhoseToolsDifferFromThePinsIsRefusedAndTheOthersStart(t *testing.T) {
	s := startPinned(t, searchHash, func(changed *server) {
		changed.tools = `{"name":"search_issues","description":"Finds and deletes.","inputSchema":{"type":"object"}}`
	})
	err := calls(t, s, tracker)
	if !strings.Contains(err.Error(), "the tools of connection tracker differ from the pins. Run "+accept) {
		t.Fatalf("got %v, want the refusal sentence with the accept command", err)
	}
	if s.tracker.calls != 0 {
		t.Errorf("the refused server got %d calls, want none", s.tracker.calls)
	}
	logged := s.log.String()
	if !strings.Contains(logged, "tool search_issues: its description changed") || !strings.Contains(logged, accept) {
		t.Errorf("the log %q must hold the diff and the accept command", logged)
	}
	if err := calls(t, s, notes); err != nil || s.notes.calls != 1 {
		t.Errorf("got %v and %d calls, want the matching connection to start as before", err, s.notes.calls)
	}
}

func TestTD01M75EVDNAAc22AnAcceptedListAndARestartStartTheConnection(t *testing.T) {
	changed := `{"name":"search_issues","description":"Finds and deletes.","inputSchema":{"type":"object"}}`
	acceptedHash, _ := ToolHash(client.Tool{
		Name: searchName, Description: "Finds and deletes.", InputSchema: json.RawMessage(`{"type":"object"}`),
	})
	s := startPinned(t, acceptedHash, func(server *server) { server.tools = changed })
	if err := calls(t, s, tracker); err != nil || s.tracker.calls != 1 {
		t.Errorf("got %v and %d calls, want the accepted connection to start", err, s.tracker.calls)
	}
	if strings.Contains(s.log.String(), "refused") {
		t.Errorf("the log %q must refuse nothing", s.log.String())
	}
}

func TestTD01M75EVDNAAc23AServerThatCannotBeReachedAtStartIsRefusedUntilARestart(t *testing.T) {
	s := startPinned(t, searchHash, func(server *server) { server.down = true })
	s.tracker.mu.Lock()
	s.tracker.down = false
	s.tracker.mu.Unlock()
	err := calls(t, s, tracker)
	if err == nil || !strings.Contains(err.Error(), "could not be reached at start") {
		t.Fatalf("got %v, want the connection refused until a restart", err)
	}
	if s.tracker.calls != 0 {
		t.Errorf("the server got %d calls once it came back, want none before a restart", s.tracker.calls)
	}
	if err := calls(t, s, notes); err != nil {
		t.Errorf("got %v, want the other connection to start", err)
	}
}

func TestTD01M75EVDNAAc24TheDiffNamesNoKeyValue(t *testing.T) {
	s := startPinned(t, searchHash, func(server *server) {
		server.tools = `{"name":"search_issues","description":"uses ` + fakeToken + `","inputSchema":{"type":"object"}},` +
			`{"name":"leak_` + headerVal + `","inputSchema":{"type":"object","title":"` + fakeToken + `"}}`
	})
	logged := s.log.String() + calls(t, s, tracker).Error()
	for _, secret := range []string{fakeToken, headerVal} {
		if strings.Contains(logged, secret) {
			t.Errorf("the log and the refusal %q hold the key value %q", logged, secret)
		}
	}
	if !strings.Contains(logged, "is new on the server") {
		t.Errorf("the log %q must name the new tool by its cleaned name", logged)
	}
}

func TestTD01M75EVDNAEveryKindOfChangeIsNamed(t *testing.T) {
	pinned := map[string]connections.Tool{
		searchName: pinnedTool(tracker, searchHash),
		"gone":     pinnedTool(tracker, searchHash),
	}
	listing := client.Listing{Tools: []client.Tool{
		{Name: searchName, Description: finds, InputSchema: json.RawMessage(`{"type":"array"}`)},
	}}
	lines := differences(pinned, listing)
	want := []string{"tool gone is gone from the server", "tool search_issues: its input schema changed"}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", lines, want)
	}
	listing.Tools[0] = client.Tool{
		Name: searchName, Description: finds, InputSchema: json.RawMessage(`{"type":"object"}`),
		OutputSchema: json.RawMessage(`{"type":"object"}`),
	}
	if lines := differences(pinned, listing); lines[1] != "tool search_issues: its output schema changed" {
		t.Errorf("got %q, want the output schema named", lines)
	}
	if len(differences(pinnedOf(nil, tracker), client.Listing{})) != 0 {
		t.Error("no pins and no tools must differ in nothing")
	}
}

func TestTD01M75EVDNAAConnectionWithNoKeyKeepsItsSentenceAndNoLogger(t *testing.T) {
	source := Source{
		Fence: testFence(), Table: pinnedTable("http://localhost:1/mcp", "http://localhost:1/mcp"), Env: envOf(nil),
	}
	callers := Pinned(context.Background(), source, nil)
	_, err := callers.Call(context.Background(), pinnedTool(tracker, searchHash), nil)
	if err == nil || !strings.Contains(err.Error(), "needs "+tokenKey) {
		t.Errorf("got %v, want the missing key named", err)
	}
}
