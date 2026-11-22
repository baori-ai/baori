package homes_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire/homes"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

// The words the tests share.
const (
	tenant     = "default"
	policies   = "policies"
	docs       = "docs"
	faq        = "faq"
	updateFile = "update-file"
	listFiles  = "list-files"
	orderWords = "order id"
)

// drive is a fake Google Drive behind the live connector: files by name in a folder, each with a version, listed one
// file a page.
type drive struct {
	files  map[string]string
	broken string
}

func (d *drive) Call(_ context.Context, tool connections.Tool, input any) (any, error) {
	asked, _ := input.(map[string]any)
	if tool.Name == d.broken {
		return nil, errors.New("drive is down")
	}
	switch tool.Name {
	case "create-file", updateFile:
		name, _ := asked["name"].(string)
		if id, ok := asked["fileId"].(string); ok {
			name = id
		}
		body, _ := asked["body"].(string)
		d.files[name] = body
		return map[string]any{"id": name, "version": fmt.Sprint(len(body))}, nil
	case "download-file":
		id, _ := asked["fileId"].(string)
		return map[string]any{"content": d.files[id]}, nil
	default:
		return d.page(asked), nil
	}
}

func (d *drive) page(asked map[string]any) map[string]any {
	names := []string{}
	for name := range d.files {
		names = append(names, name)
	}
	sort.Strings(names)
	at := 0
	if token, ok := asked["pageToken"].(string); ok {
		_, _ = fmt.Sscan(token, &at)
	}
	answer := map[string]any{"files": []any{}}
	if at < len(names) {
		name := names[at]
		answer["files"] = []any{map[string]any{"id": name, "name": name, "version": fmt.Sprint(len(d.files[name]))}}
		if at+1 < len(names) {
			answer["nextPageToken"] = fmt.Sprint(at + 1)
		}
	}
	return answer
}

func driveTools() *connections.Tools {
	tools := &connections.Tools{Format: 1, Tools: map[string]connections.Tool{}}
	for _, name := range []string{"create-file", listFiles, updateFile, "download-file"} {
		tools.Tools["docs/"+name] = connections.Tool{Connection: docs, Name: name}
	}
	return tools
}

func usage() homes.Usage {
	return homes.Usage{Format: 1, Knowledge: map[string]homes.Set{
		policies: {Home: docs, Folder: "folder-1"}, faq: {Home: docs}, "notes": {Home: homes.RunDatabase},
	}}
}

func deps(d *drive) homes.Deps {
	return homes.Deps{
		Usage: usage(), Driver: func(string) string { return "google-drive" }, Tools: driveTools(), Live: d,
	}
}

func learned(set, name, text, state string) kwire.Document {
	l := &kwire.Learning{State: state, Origin: string(hooks.OriginLearned), Lesson: "L-1", ApprovedBy: "lina"}
	return kwire.Document{Set: set, Source: "learned", Document: name, Learning: l, Passages: []kwire.Passage{
		{Text: text, Address: name, Document: name, Learning: l},
	}}
}

// TestALearnedDocumentLivesInItsHome stores a learned document of a homed set on the home, updates it there on the
// next version, keeps a synced document and every other set in the run database, and searches both together.
func TestALearnedDocumentLivesInItsHome(t *testing.T) {
	d := &drive{files: map[string]string{}}
	driver, err := homes.Wrap(searching{Driver: knowledgefake.New()}, deps(d))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, doc := range []kwire.Document{
		learned(policies, "refunds", "Refunds need the order id.", hooks.StateWaiting),
		learned(policies, "refunds", "Refunds need the order id.", hooks.StateApproved),
		learned(policies, "returns", "Returns need the receipt.", hooks.StateWaiting),
		learned(policies, "returns", "Returns need the receipt.", hooks.StateApproved),
	} {
		if _, _, err := driver.StoreDocument(ctx, tenant, doc); err != nil {
			t.Fatal(err)
		}
	}
	synced := learned(policies, "handbook", "The order id is on the receipt.", hooks.StateApproved)
	synced.Learning = nil
	if _, _, err := driver.StoreDocument(ctx, tenant, synced); err != nil {
		t.Fatal(err)
	}
	if len(d.files) != 2 || !strings.Contains(d.files["refunds.json"], "approved") {
		t.Fatalf("the home holds %v", d.files)
	}
	checkSearches(t, driver)
	checkDelegates(t, driver)
}

// checkSearches searches the homed set with the run database's document beside the home's, one passage when only one
// is asked for, by meaning, and a set of the run database alone.
func checkSearches(t *testing.T, driver kwire.Driver) {
	t.Helper()
	ctx := context.Background()
	for _, asked := range []struct {
		search kwire.Search
		want   int
		meant  bool
	}{
		{kwire.Search{Tenant: tenant, Set: policies, Words: orderWords}, 2, false},
		{kwire.Search{Tenant: tenant, Set: policies, Words: orderWords, Limit: 1}, 1, false},
		{kwire.Search{Tenant: tenant, Set: policies, Words: orderWords, Limit: 1}, 1, true},
		{kwire.Search{Tenant: tenant, Set: "notes", Words: "x"}, 0, false},
	} {
		search := driver.SearchWords
		if asked.meant {
			search = driver.SearchMeaning
		}
		if found, err := search(ctx, asked.search); err != nil || len(found) != asked.want {
			t.Errorf("searching %+v found %+v (%v)", asked.search, found, err)
		}
	}
}

func checkDelegates(t *testing.T, driver kwire.Driver) {
	t.Helper()
	ctx := context.Background()
	scope := kwire.Scope{Tenant: tenant, Set: policies}
	listed, err := driver.ListDocuments(ctx, scope)
	if err != nil || len(listed) != 1 {
		t.Fatalf("the run database lists %+v (%v)", listed, err)
	}
	if counted, err := driver.Count(ctx, scope); err != nil || counted.Documents != 1 {
		t.Fatalf("the run database counts %+v (%v)", counted, err)
	}
	if removed, err := driver.DeleteDocument(ctx, scope, "handbook"); err != nil || removed == 0 {
		t.Fatalf("the delete removed %d (%v)", removed, err)
	}
	if _, err := driver.DeleteSubject(ctx, tenant, "customer", "d"); err != nil {
		t.Fatal(err)
	}
	if driver.Declare().Driver == "" {
		t.Fatal("the driver declared no driver")
	}
}

// TestAHomeThatCannotBeReachedFailsWithNothing fails a store and a search of a homed set whose connection does not
// answer, the search answering no passage, and a run database search that fails stays failed.
func TestAHomeThatCannotBeReachedFailsWithNothing(t *testing.T) {
	ctx := context.Background()
	for _, broken := range []string{listFiles, updateFile} {
		d := &drive{files: map[string]string{}}
		driver, _ := homes.Wrap(knowledgefake.New(), deps(d))
		doc := learned(faq, "hours", "Open nine to five.", hooks.StateApproved)
		if _, _, err := driver.StoreDocument(ctx, tenant, doc); err != nil {
			t.Fatal(err)
		}
		d.broken = broken
		if _, _, err := driver.StoreDocument(ctx, tenant, doc); !errors.Is(err, hooks.ErrHomeUnreachable) {
			t.Fatalf("with %s down the store gave %v", broken, err)
		}
	}
	d := &drive{files: map[string]string{}, broken: listFiles}
	driver, _ := homes.Wrap(knowledgefake.New(), deps(d))
	if found, err := driver.SearchWords(ctx, kwire.Search{Set: faq, Words: "open"}); !errors.Is(err,
		hooks.ErrHomeUnreachable) || found != nil {
		t.Fatalf("an unreachable home answered %+v (%v)", found, err)
	}
	failing, _ := homes.Wrap(searching{Driver: knowledgefake.New(), down: true}, deps(d))
	if _, err := failing.SearchWords(ctx, kwire.Search{Set: faq}); err == nil {
		t.Fatal("a failing run database search answered")
	}
	if _, err := failing.SearchMeaning(ctx, kwire.Search{Set: faq}); err == nil {
		t.Fatal("a failing run database meaning search answered")
	}
}

// searching is the run database's knowledge driver with a meaning search that finds nothing, or with both searches
// down.
type searching struct {
	*knowledgefake.Driver
	down bool
}

var errDown = errors.New("down")

func (s searching) SearchWords(ctx context.Context, search kwire.Search) ([]kwire.Passage, error) {
	if s.down {
		return nil, errDown
	}
	return s.Driver.SearchWords(ctx, search)
}

func (s searching) SearchMeaning(context.Context, kwire.Search) ([]kwire.Passage, error) {
	if s.down {
		return nil, errDown
	}
	return nil, nil
}

// TestTheHomeCallsGoThroughTheCompiledTools refuses a home call on a guard with no live connector, with no tools
// table, and of a tool the table does not hold.
func TestTheHomeCallsGoThroughTheCompiledTools(t *testing.T) {
	doc := learned(faq, "hours", "Open nine to five.", hooks.StateApproved)
	for name, change := range map[string]func(*homes.Deps){
		"no live connector": func(d *homes.Deps) { d.Live = nil },
		"no tools table":    func(d *homes.Deps) { d.Tools = nil },
		"a missing tool":    func(d *homes.Deps) { delete(d.Tools.Tools, "docs/list-files") },
	} {
		given := deps(&drive{files: map[string]string{}})
		change(&given)
		driver, _ := homes.Wrap(knowledgefake.New(), given)
		if _, _, err := driver.StoreDocument(context.Background(), tenant, doc); !errors.Is(err,
			hooks.ErrHomeUnreachable) {
			t.Errorf("%s gave %v", name, err)
		}
	}
}

// TestWrapKeepsTheDriverItWasGiven gives the driver as it is with no homed set or no driver, keeps the re-reads of a
// store that keeps them, and refuses a home whose connector keeps no documents.
func TestWrapKeepsTheDriverItWasGiven(t *testing.T) {
	inner := knowledgefake.New()
	if same, err := homes.Wrap(inner, homes.Deps{}); err != nil || same != kwire.Driver(inner) {
		t.Fatalf("with no homes Wrap gave %v (%v)", same, err)
	}
	if none, err := homes.Wrap(nil, deps(&drive{})); err != nil || none != nil {
		t.Fatalf("with no driver Wrap gave %v (%v)", none, err)
	}
	st, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s3 := deps(&drive{})
	s3.Driver = homes.DriversOf(&connections.Table{Connections: map[string]connections.Connection{
		docs: {Driver: "s3"},
	}})
	wrapped, err := homes.Wrap(st.Knowledge(embedded.Name), s3)
	if _, keeps := wrapped.(interface {
		HeldModel(ctx context.Context, tenant, set string) (string, error)
	}); err != nil || !keeps {
		t.Fatalf("the re-reads were lost: %T (%v)", wrapped, err)
	}
	refused := deps(&drive{})
	refused.Driver = homes.DriversOf(nil)
	if _, err := homes.Wrap(inner, refused); !errors.Is(err, homes.ErrNoHome) {
		t.Fatalf("a connector with no documents gave %v", err)
	}
	refused.Driver = nil
	if _, err := homes.Wrap(inner, refused); !errors.Is(err, homes.ErrNoHome) {
		t.Fatalf("no driver names gave %v", err)
	}
}

// TestTheUsageFileIsRead reads every set in the run database with no file, the homes a file names, and stops on a
// file that does not read.
func TestTheUsageFileIsRead(t *testing.T) {
	dir := t.TempDir()
	if read, err := homes.Read(dir); err != nil || len(read.Knowledge) != 0 {
		t.Fatalf("with no file: %+v (%v)", read, err)
	}
	path := filepath.Join(dir, homes.File)
	text := `{"format":1,"memory":{"home":"run-database"},"knowledge":{"policies":{"home":"docs","folder":"kb"}}}`
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if read, err := homes.Read(dir); err != nil || read.Knowledge[policies] != (homes.Set{Home: docs, Folder: "kb"}) {
		t.Fatalf("with a file: %+v (%v)", read, err)
	}
	if err := os.WriteFile(path, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := homes.Read(dir); err == nil || !strings.Contains(err.Error(), "run baori build") {
		t.Fatalf("a broken file gave %v", err)
	}
}
