package connector_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestLiveSendsAnMCPToolToItsClientsAndEveryOtherToolToTheExecutor(t *testing.T) {
	l := newLive(t, nil)
	l.server.Script(vendortest.Answer{Body: answerA})
	both := &connector.Live{HTTP: l.executor}
	tool, _ := l.executor.Tools.Find(thingGet)
	if output, err := both.Call(context.Background(), tool, map[string]any{"id": "a"}); err != nil || output == nil {
		t.Errorf("a package tool must go to the executor, got %v %v", output, err)
	}
	if err := both.Expresses(tool); err != nil {
		t.Errorf("the executor expresses a package tool, got %v", err)
	}
	mcp := connections.Tool{Connection: "tracker", Source: connections.SourceMCP}
	if _, err := both.Call(context.Background(), mcp, nil); !isStated(err) ||
		!strings.Contains(err.Error(), "not an mcp connection") {
		t.Errorf("an mcp tool with no clients must be refused, got %v", err)
	}
	none := &connector.Live{}
	if _, err := none.Call(context.Background(), tool, nil); !isStated(err) {
		t.Errorf("a package tool with no executor must be refused, got %v", err)
	}
	if err := none.Expresses(tool); !errors.Is(err, connector.ErrNotExpressed) {
		t.Errorf("nothing expresses with no executor, got %v", err)
	}
	if err := l.executor.Expresses(mcp); !errors.Is(err, connector.ErrNotExpressed) {
		t.Errorf("the executor does not express an mcp tool, got %v", err)
	}
}

func TestAC24AToolBuiltWithoutARequestOrOnAConnectionWithNoServerKeepsItsSentence(t *testing.T) {
	l := newLive(t, nil)
	tool, _ := l.executor.Tools.Find(thingGet)
	old := tool
	old.Request = nil
	if err := l.executor.Expresses(old); !strings.Contains(err.Error(), "Run baori build again") {
		t.Errorf("a tool with no request must ask for a build, got %v", err)
	}
	connection := l.executor.Source.Table.Connections[payName]
	connection.Server = ""
	l.executor.Source.Table.Connections[payName] = connection
	if err := l.executor.Expresses(tool); !strings.Contains(err.Error(), "no https server") {
		t.Errorf("a connection with no server must be named, got %v", err)
	}
	connection.Source = &connections.Source{Server: "https://" + vendorHost}
	l.executor.Source.Table.Connections[payName] = connection
	if err := l.executor.Expresses(tool); err != nil {
		t.Errorf("a source server must do, got %v", err)
	}
}

func TestARefusedSignInARateLimitAndAFailedFieldWithNoReasonAreStated(t *testing.T) {
	l := newLive(t, &connections.Live{Retries: new(int)})
	l.server.Script(vendortest.Answer{Status: http.StatusUnauthorized}, vendortest.Answer{Status: 429},
		vendortest.Answer{Body: `{"ok":false}`}, vendortest.Answer{
			Body:   "plain words",
			Header: map[string]string{"Content-Type": "text/plain"},
		})
	if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); !errors.Is(err,
		connector.ErrSignIn) {
		t.Errorf("a 401 must name the sign-in, got %v", err)
	}
	if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); !isStated(err) ||
		!strings.Contains(err.Error(), "rate limited") {
		t.Errorf("a 429 past the retries must be stated, got %v", err)
	}
	if _, err := l.run(operation(), t, messageOut, map[string]any{textField: "hi"}); !strings.Contains(err.Error(),
		`ok is "false"`) {
		t.Errorf("a failed field with no reason must name the field, got %v", err)
	}
	if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); err == nil ||
		!strings.Contains(err.Error(), "output schema") {
		t.Errorf("a text answer must fail an object schema, got %v", err)
	}
	if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": 5}); !isStated(err) {
		t.Errorf("an input the schema refuses must be stated, got %v", err)
	}
}

func TestAC39TheGuardSaysWhichToolsALiveRunCallsAndWhyTheOthersRefuse(t *testing.T) {
	l := newLive(t, nil)
	tools := &connections.Tools{Format: connections.ToolsFormat, Tools: map[string]connections.Tool{}}
	for name, tool := range l.executor.Tools.Tools {
		tools.Tools[name] = tool
	}
	held, _ := tools.Find(thingGet)
	header := held
	header.Request = &connections.Request{Refused: "its parameter X-Trace is a header, which the guard does not send live"}
	tools.Tools[payName+"/traced"] = header
	tools.Tools["tracker/search"] = connections.Tool{Connection: "tracker", Source: connections.SourceMCP}
	found := connector.Callable(l.executor.Source.Table, tools)
	byName := map[string]connector.Callability{}
	for _, line := range found {
		byName[line.Tool] = line
	}
	if _, listed := byName["tracker/search"]; listed {
		t.Errorf("an mcp tool is not the executor's to answer, got %v", found)
	}
	if line := byName[thingGet]; !line.Live || len(line.Hosts) == 0 || line.Refused != "" {
		t.Errorf("an expressed tool must be live with its hosts, got %+v", line)
	}
	if line := byName[payName+"/traced"]; line.Live || !strings.Contains(line.Refused, "X-Trace is a header") {
		t.Errorf("a header tool must keep its sentence, got %+v", line)
	}
	if empty := connector.Callable(nil, tools); empty[0].Live {
		t.Errorf("with no connections nothing is live, got %+v", empty)
	}
}

const (
	notionName = "notion"
	notionRead = notionName + "/read-blocks"
	inPath     = "path"
)

// sourceOnlyTools are the tools the connector packages' source blocks name: the changes, read, export and search tool
// a knowledge sync calls. The Notion, SharePoint and Google Drive READMEs quote this list.
//
//nolint:gochecknoglobals // the one list the source-only proofs and the READMEs share
var sourceOnlyTools = []string{
	"google-drive/download-file", "google-drive/export-file", "google-drive/list-files",
	"notion/query-database", "notion/read-blocks", "notion/search-pages",
	"sharepoint/download-file", "sharepoint/list-changes",
}

// packageSource reads the source block of a connector package's package.json, as the build copies it to the
// connection, or nil for a package with none.
func packageSource(t *testing.T, folder string) *connections.Source {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(folder, "package.json")) //nolint:gosec // a package folder of this repo
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Baori struct {
			Source *connections.Source `json:"source"`
		} `json:"baori"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("%s: %v", folder, err)
	}
	return manifest.Baori.Source
}

// @obligation AC-1006
func TestAC1006TheSourceOnlyToolsOfTheConnectorManifestsAreTheListTheReadmesQuote(t *testing.T) {
	folders, err := filepath.Glob("../../../packages/connector-*")
	if err != nil {
		t.Fatal(err)
	}
	found := []string{}
	for _, folder := range folders {
		source := packageSource(t, folder)
		if source == nil {
			continue
		}
		driver := strings.TrimPrefix(filepath.Base(folder), "connector-")
		for _, name := range connector.SourceToolsOf(source) {
			found = append(found, driver+"/"+name)
		}
	}
	slices.Sort(found)
	if !slices.Equal(slices.Compact(found), sourceOnlyTools) {
		t.Fatalf("the manifests name the source-only tools %v, want %v", found, sourceOnlyTools)
	}
}

// notionTable is a live guard's notion connection with its source block copied from the package, as the build
// compiles it, and the notion/read-blocks tool as the build compiles it from the package.
func notionTable(t *testing.T) (*connections.Table, *connections.Tools) {
	t.Helper()
	table := &connections.Table{Format: 1, Connections: map[string]connections.Connection{notionName: {
		Driver: notionName, Hosts: []string{"api.notion.com"}, Server: "https://api.notion.com",
		Source: packageSource(t, "../../../packages/connector-notion"),
	}}}
	tools := &connections.Tools{Format: 1, Tools: map[string]connections.Tool{
		notionRead: {
			Connection: notionName, Source: connections.SourcePackage, Access: readScope, Method: http.MethodGet,
			Path: "/v1/blocks/{block_id}/children", Hash: "sha256:read-blocks",
			Input:  schemaOf(`{"type":"object","properties":{"block_id":{"type":"string"}}}`),
			Output: schemaOf(`{"type":"object"}`),
			Request: &connections.Request{
				Body: "none", In: map[string]string{"block_id": inPath},
			},
		},
	}}
	return table, tools
}

// TestAgentGrantOfASourceOnlyToolIsNotLiveCallable is the source-tool-live-proof seam: an agent step granted
// notion/read-blocks is not live-callable, in what the guard answers doctor and at the step's own live check, while
// the knowledge sync still calls the tool through the executor.
//
// @obligation AC-1005
func TestAgentGrantOfASourceOnlyToolIsNotLiveCallable(t *testing.T) {
	table, tools := notionTable(t)
	found := connector.Callable(table, tools)
	if len(found) != 1 || found[0].Live || !strings.Contains(found[0].Refused, "only as a knowledge set's source") {
		t.Fatalf("Callable answers %+v, want notion/read-blocks not live-callable as a source-only tool", found)
	}
	live := &connector.Live{HTTP: &connector.Executor{Tools: tools, Source: connector.Source{Table: table}}}
	step := &plan.Step{ID: readScope, Kind: plan.KindTool, Tool: notionRead, Connection: notionName, Access: readScope}
	err := grant.ExpressedRefusal(tools, step, map[string]any{"block_id": "b1"}, grant.ExpressesOf(live))
	if !errors.Is(err, grant.ErrToolRefused) || !strings.Contains(err.Error(), "only as a knowledge set's source") {
		t.Fatalf("an agent step granted notion/read-blocks is refused with %v, want the source-only sentence", err)
	}
	tool, _ := tools.Find(notionRead)
	if err := live.HTTP.Expresses(tool); err != nil {
		t.Errorf("the executor a knowledge sync calls through must still express the source tool, got %v", err)
	}
	other := table.Connections[notionName]
	other.Source = nil
	table.Connections[notionName] = other
	if line := connector.Callable(table, tools); !line[0].Live {
		t.Errorf("a package tool no source block names stays live-callable, got %+v", line)
	}
}
