package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/workerset"
	"github.com/baori-ai/baori/runtime/internal/guardsync"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const (
	libraryConnection = "sharepoint"
	librarySet        = "handbook"
	libraryPlace      = "drive-policies"
	wordMedia         = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	leaveID           = "item-leave"
	expensesID        = "item-expenses"
	deletedField      = "deleted"
)

// libraryPlan is a plan whose knowledge step searches the handbook set from one SharePoint library.
const libraryPlan = `{"plan": 1, "agent": "ask-the-handbook", "version": "1.0.0", "steps": [{"id": "answer",
"kind": "sequence", "steps": [{"id": "library", "kind": "knowledge", "set": "handbook", "verb": "search",
"forReads": ["input.question"], "maxKb": 2, "dataClass": "internal", "sources": [{"kind": "connection",
"connection": "sharepoint", "location": "drive-policies"}]}]}]}`

// libraryFile is one file of the fake library: its name, media type, text and the version it last changed at.
type libraryFile struct {
	name, media, text string
	at                int
}

// library stands in for the worker running the SharePoint fake tools: list-changes gives what changed since the
// token, download-file one file. A withdrawn library refuses every call, as a project Tool.fake that throws does.
type library struct {
	mu        sync.Mutex
	version   int
	files     map[string]libraryFile
	gone      map[string]int
	withdrawn bool
	asked     []workerwire.ExecuteRequest
	dialled   []string
}

func newLibrary() *library {
	return &library{version: 1, gone: map[string]int{}, files: map[string]libraryFile{
		leaveID:         {"leave-policy.md", "text/markdown", "# Leave policy\n\nStaff get 25 days of leave.\n", 1},
		expensesID:      {"expenses-policy.md", "text/markdown", "# Expenses policy\n\nClaim within 30 days.\n", 1},
		"item-rota":     {"rota.docx", wordMedia, "PK", 1},
		"item-contract": {"supplier.pdf", "application/pdf", "%PDF-1.7", 1},
	}}
}

func (l *library) change(id, text string) {
	l.version++
	file := l.files[id]
	file.text, file.at = text, l.version
	l.files[id] = file
}

func (l *library) remove(id string) {
	l.version++
	delete(l.files, id)
	l.gone[id] = l.version
}

func (l *library) Execute(_ context.Context, req workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, req)
	asked, _ := req.Input.(map[string]any)
	tool, _ := asked["tool"].(string)
	input, _ := asked["input"].(map[string]any)
	if l.withdrawn {
		return workerwire.ExecuteResponse{}, &workerwire.CallError{Message: tool + " threw: access to the library " +
			"was withdrawn"}
	}
	if tool == "sharepoint/download-file" {
		file := l.files[input["item_id"].(string)]
		return workerwire.ExecuteResponse{Output: map[string]any{"content": file.text, "mediaType": file.media}}, nil
	}
	token, _ := input["token"].(string)
	_, since, _ := strings.Cut(token, "delta-")
	from, _ := strconv.Atoi(since)
	value := []any{}
	for id, file := range l.files {
		if file.at > from {
			value = append(value, map[string]any{"id": id, "name": file.name})
		}
	}
	for id, at := range l.gone {
		if at > from {
			value = append(value, map[string]any{"id": id, deletedField: map[string]any{"state": deletedField}})
		}
	}
	link := "https://graph.example/delta?token=delta-" + strconv.Itoa(l.version)
	return workerwire.ExecuteResponse{Output: map[string]any{"value": value, "@odata.deltaLink": link}}, nil
}

// libraryTable is the connections table of the play: SharePoint with its source ability, its server the live stand-in
// a fakes sync must never reach.
func libraryTable(live string) *connections.Table {
	return &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		libraryConnection: {Driver: "sharepoint", Server: live, Source: &connections.Source{
			Server: live,
			Changes: connections.SourceChanges{
				Tool: "list-changes", Marker: "token", Next: "@odata.nextLink", Done: "@odata.deltaLink",
				Items: "value", ID: "id", Deleted: deletedField, Name: "name", Location: "drive_id",
			},
			Read: connections.SourceRead{
				Tool: "download-file", ID: "item_id", Location: "drive_id", Body: "content", Media: "mediaType",
			},
		}},
	}}
}

// fakesBench is a fakes guard's sync service over the library, with the live stand-in that fails the test when any
// request reaches it.
type fakesBench struct {
	service *syncs.Service
	library *library
	store   *knowledgefake.Driver
	live    *httptest.Server
}

// libraryPlans loads the handbook plan.
func libraryPlans(t *testing.T) *server.Plans {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ask-the-handbook.json"), []byte(libraryPlan), 0o600); err != nil {
		t.Fatalf("writing the plan: %v", err)
	}
	plans := server.NewPlans(os.DirFS(dir), func(*plan.Plan) error { return nil })
	if err := plans.Reload(); err != nil {
		t.Fatalf("loading the plan: %v", err)
	}
	return plans
}

func newFakesBench(t *testing.T) *fakesBench {
	t.Helper()
	live := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("a fakes sync reached the far side live: %s %s", r.Method, r.URL)
	}))
	t.Cleanup(live.Close)
	held := newLibrary()
	sources := sourcesOf(serving{options: serveOptions{Mode: engine.ModeFakes}}, libraryTable(live.URL), nil)
	sources.fakes.Dial = func(address string) guardsync.ToolRunner {
		held.dialled = append(held.dialled, address)
		return held
	}
	store := knowledgefake.New()
	service := syncsOf(serving{}, libraryPlans(t), engineParts{knowledge: &knowledgestep.Store{Driver: store}}, sources)
	service.Workers = func() ([]workerset.Status, error) {
		return []workerset.Status{{Generation: 0, Address: "http://old"}, {
			Generation: 1, Address: "http://new",
			Current: true,
		}}, nil
	}
	return &fakesBench{service: service, library: held, store: store, live: live}
}
