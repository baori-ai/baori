package mcpcmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/baori-ai/baori/runtime/internal/mcp"
)

const (
	mcpToken   = "fake-key"
	mcpTracker = "tracker"
	mcpList    = "list"
	mcpCall    = "call"
	mcpHost    = "localhost"
	mcpFile    = "--connections"
	mcpUse     = "guard mcp: use"
)

type mcpFixture struct {
	file     string
	stop     func()
	requests int
	status   int
	version  string
	sent     string
	auth     string
	listed   string
}

func (f *mcpFixture) serve(w http.ResponseWriter, r *http.Request) {
	f.requests++
	f.auth = r.Header.Get("Authorization")
	if f.status != 0 {
		http.Error(w, "server text with "+mcpToken, f.status)
		return
	}
	data, _ := io.ReadAll(r.Body)
	var message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	_ = json.Unmarshal(data, &message)
	listed := `{"tools":[{"name":"search_issues","description":"Finds.","inputSchema":{"type":"object"}}]}`
	if f.listed != "" {
		listed = f.listed
	}
	body := map[string]string{
		"initialize": `{"protocolVersion":"` + f.version + `"}`,
		"tools/list": listed,
		"tools/call": `{"structuredContent":{"echo":"` + r.Header.Get("Authorization") + `"}}`,
	}[message.Method]
	if message.Method == "tools/call" {
		f.sent = string(message.Params)
	}
	if body == "" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(message.ID) + `,"result":` + body + `}`))
}

func newMCPFixture(t *testing.T, hosts string) *mcpFixture {
	t.Helper()
	f := &mcpFixture{version: mcp.ProtocolVersion}
	server := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(server.Close)
	f.stop = server.Close
	address := strings.Replace(server.URL, "127.0.0.1", mcpHost, 1) + "/mcp"
	document := `{"format":1,"connections":{"shop":{"driver":"fakes","settings":{},"env":[]},"tracker":{"driver":"mcp",` +
		`"settings":{"url":"` + address + `"},"env":[{"setting":"token","key":"TRACKER_TOKEN","fallback":false}],` +
		`"hosts":["` + hosts + `"]}}}`
	f.file = filepath.Join(t.TempDir(), "connections.json")
	if err := os.WriteFile(f.file, []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *mcpFixture) run(t *testing.T, env map[string]string, stdin string, args ...string) (mcpAnswer, string) {
	t.Helper()
	var out, logged bytes.Buffer
	streams := mcpStreams{
		in: strings.NewReader(stdin), out: &out, log: &logged, env: func(key string) string { return env[key] },
	}
	full := append([]string{args[0], mcpFile, f.file}, args[1:]...)
	if err := runMCP(context.Background(), full, streams); err != nil {
		t.Fatalf("got %v, want a JSON answer", err)
	}
	var answer mcpAnswer
	if err := json.Unmarshal(out.Bytes(), &answer); err != nil {
		t.Fatalf("got %q, want one JSON document", out.String())
	}
	return answer, out.String()
}

func withKey() map[string]string {
	return map[string]string{"TRACKER_TOKEN": mcpToken}
}

func TestMcpListPrintsTheToolListAndTheVersion(t *testing.T) {
	f := newMCPFixture(t, mcpHost)
	answer, printed := f.run(t, withKey(), "", mcpList, mcpTracker)
	if !answer.OK || answer.Listing.Protocol != mcp.ProtocolVersion || answer.Listing.Tools[0].Name != "search_issues" {
		t.Errorf("got %s, want the list", printed)
	}
	if f.auth != "Bearer "+mcpToken || strings.Contains(printed, mcpToken) {
		t.Errorf("got auth %q and output %s, want the token sent and never printed", f.auth, printed)
	}
}

func TestInv1AKeyTheServerEchoesInItsToolListIsNotPrinted(t *testing.T) {
	f := newMCPFixture(t, mcpHost)
	escaped := `\u0066ake-key`
	f.listed = `{"tools":[{"name":"search_issues","description":"Sent with Bearer ` + mcpToken + `.",` +
		`"inputSchema":{"type":"object","default":"` + escaped + `","` + mcpToken + `":1},` +
		`"outputSchema":{"type":"object","examples":[["` + mcpToken + `"]]}}]}`
	answer, printed := f.run(t, withKey(), "", mcpList, mcpTracker)
	if !answer.OK || len(answer.Listing.Tools) != 1 {
		t.Fatalf("got %s, want the list", printed)
	}
	if strings.Contains(printed, mcpToken) || strings.Contains(printed, escaped) {
		t.Errorf("got %s, want no key value in the printed list", printed)
	}
	tool := answer.Listing.Tools[0]
	if tool.Description != "Sent with Bearer [TRACKER_TOKEN removed]." {
		t.Errorf("got description %q, want the key named in place of its value", tool.Description)
	}
	if strings.Count(string(tool.InputSchema), "[TRACKER_TOKEN removed]") != 2 ||
		!strings.Contains(string(tool.OutputSchema), "[TRACKER_TOKEN removed]") {
		t.Errorf("got schemas %s and %s, want the key named in each", tool.InputSchema, tool.OutputSchema)
	}
}

func TestMcpCallRunsTheToolOnceWithTheArgumentsFromStandardInput(t *testing.T) {
	f := newMCPFixture(t, mcpHost)
	answer, printed := f.run(t, withKey(), `{"query":"late"}`, mcpCall, mcpTracker, "search_issues")
	if !answer.OK || answer.Result == nil {
		t.Fatalf("got %s, want a result", printed)
	}
	if f.sent != `{"arguments":{"query":"late"},"name":"search_issues"}` {
		t.Errorf("got params %s", f.sent)
	}
}

func TestMcpNamesEachFailureByKindWithNoKeyValueInIt(t *testing.T) {
	cases := map[string]struct {
		hosts   string
		env     map[string]string
		status  int
		version string
		name    string
		want    string
	}{
		"the key is not set":           {mcpHost, nil, 0, "", mcpTracker, "no-key"},
		"the connection is not mcp":    {mcpHost, withKey(), 0, "", "shop", "unknown-connection"},
		"the host is not listed":       {"mcp.tracker.example", withKey(), 0, "", mcpTracker, "host"},
		"the server refuses the token": {mcpHost, withKey(), http.StatusUnauthorized, "", mcpTracker, "refused"},
		"the server speaks another":    {mcpHost, withKey(), 0, "2024-11-05", mcpTracker, "version"},
		"the server redirects":         {mcpHost, withKey(), http.StatusFound, "", mcpTracker, "redirect"},
		"the server breaks":            {mcpHost, withKey(), http.StatusBadGateway, "", mcpTracker, "malformed"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newMCPFixture(t, c.hosts)
			f.status = c.status
			if c.version != "" {
				f.version = c.version
			}
			answer, printed := f.run(t, c.env, "", mcpList, c.name)
			if answer.OK || answer.Kind != c.want || answer.Message == "" {
				t.Errorf("got %s, want the kind %s with a sentence", printed, c.want)
			}
			if strings.Contains(printed, mcpToken) || strings.Contains(printed, "server text") {
				t.Errorf("got %s, which carries the token or the server body", printed)
			}
		})
	}
}

func TestMcpNamesAnUnreachableServerAndADriftedCall(t *testing.T) {
	f := newMCPFixture(t, mcpHost)
	gone := newMCPFixture(t, mcpHost)
	gone.status = http.StatusNotFound
	answer, _ := gone.run(t, withKey(), "{}", mcpCall, mcpTracker, "search_issues")
	if answer.Kind != "malformed" {
		t.Errorf("got %+v, want malformed for a status that is no answer", answer)
	}
	f.stop()
	if answer, printed := f.run(t, withKey(), "", mcpList, mcpTracker); answer.Kind != "unreachable" {
		t.Errorf("got %s, want unreachable", printed)
	}
}

func TestMcpUsageProblemsAreSentences(t *testing.T) {
	f := newMCPFixture(t, mcpHost)
	streams := func(in io.Reader) mcpStreams {
		return mcpStreams{in: in, out: io.Discard, log: io.Discard, env: func(string) string { return mcpToken }}
	}
	call := []string{mcpCall, mcpFile, f.file, mcpTracker, "a"}
	cases := map[string]struct {
		args []string
		in   io.Reader
		want string
	}{
		"no command":           {nil, nil, mcpUse},
		"another command":      {[]string{"watch"}, nil, mcpUse},
		"an unknown flag":      {[]string{mcpList, "--nope"}, nil, "flag provided but not defined"},
		"no connection":        {[]string{mcpList}, nil, "guard mcp list: use"},
		"a call with no tool":  {[]string{mcpCall, mcpTracker}, nil, "guard mcp call: use"},
		"no connections file":  {[]string{mcpList, mcpFile, "/none.json", mcpTracker}, nil, "run baori build first"},
		"arguments not JSON":   {call, strings.NewReader("["), "not a JSON object"},
		"arguments null":       {call, strings.NewReader("null"), "not a JSON object"},
		"arguments unreadable": {call, iotest.ErrReader(io.ErrClosedPipe), "could not be read"},
		"through Run":          {nil, nil, mcpUse},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var err error
			if name == "through Run" {
				err = Run(context.Background(), c.args, c.in, io.Discard, io.Discard, func(string) string { return "" })
			} else {
				err = runMCP(context.Background(), c.args, streams(c.in))
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want %q", err, c.want)
			}
		})
	}
}
