package entries_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

const example = "../../../packages/contract/examples/entries/entries.json"

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return data
}

func TestTheEmbeddedSchemaIsAByteCopyOfTheContract(t *testing.T) {
	contract := read(t, "../../../packages/contract/schema/entries.json")
	if !bytes.Equal(contract, read(t, "entries.schema.json")) {
		t.Fatal("entries.schema.json differs from the contract, run go generate ./internal/entries")
	}
}

func TestAC14TheExampleParsesAndATableAnswersByKindPathAndAgent(t *testing.T) {
	table, err := entries.Parse(read(t, example))
	if err != nil {
		t.Fatalf("parsing the example: %v", err)
	}
	route, ok := table.HTTP("/support/refunds/")
	if !ok || route.Agent != "refund" || route.RateLimit.Count != 60 || route.Auth.Scope != "support" {
		t.Errorf("got %+v, %v, want refund at /support/refunds", route, ok)
	}
	if _, ok := table.HTTP("/nothing"); ok {
		t.Error("an unrouted path was found")
	}
}

func TestAC36ASchedulerOnlyAgentIsNotCallableAndOpenSaysWhetherAnyRouteIsPublic(t *testing.T) {
	table, err := entries.Parse(read(t, example))
	if err != nil {
		t.Fatalf("parsing the example: %v", err)
	}
	if got := len(table.OfKind(entries.KindSchedule)); got != 3 {
		t.Errorf("got %d schedules, want 3", got)
	}
	if got := len(table.Callable("refund")); got != 2 {
		t.Errorf("got %d callable routes of refund, want 2", got)
	}
	if len(table.Callable("nightly-report")) != 0 {
		t.Error("a scheduled-only agent is callable on demand")
	}
	if _, ok := table.MCP("refund"); !ok {
		t.Error("refund has no mcp route")
	}
	if _, ok := table.MCP("order-status"); ok {
		t.Error("order-status has an mcp route")
	}
	if !table.Open() || (&entries.Table{}).Open() {
		t.Error("Open does not say whether a public route exists")
	}
	if entries.PathKey("/") != "/" {
		t.Error("the root lost its slash")
	}
}

func TestAC26AMissingOrInvalidFileIsRefusedAndTheSourceRoutesNothing(t *testing.T) {
	folder := t.TempDir()
	broken := filepath.Join(folder, "entries.json")
	if err := os.WriteFile(broken, []byte(`{"entries":1,"routes":[{"kind":"webhook"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(folder, "missing.json"), broken} {
		source := entries.NewSource(path)
		if _, err := source.Read(); !errors.Is(err, entries.ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", path, err)
		}
		if len(source.Table().Routes) != 0 {
			t.Errorf("%s: a source routes something before a good read", path)
		}
	}
	if _, err := entries.Parse([]byte("{")); !errors.Is(err, entries.ErrInvalid) {
		t.Errorf("got %v, want ErrInvalid for broken JSON", err)
	}
	empty, err := entries.NewSource("").Read()
	if err != nil || len(empty.Routes) != 0 {
		t.Errorf("got %v, %v, want the empty table from no file", empty, err)
	}
}

func TestASourceRoutesFromTheTableItIsGiven(t *testing.T) {
	source := entries.NewSource("")
	table := &entries.Table{Routes: []entries.Route{{Kind: entries.KindMCP, Agent: "refund"}}}
	source.Set(table)
	if source.Table() != table {
		t.Error("the source does not route from the table it was given")
	}
	if _, err := entries.NewSource(t.TempDir()).Read(); !errors.Is(err, entries.ErrInvalid) {
		t.Errorf("got %v, want ErrInvalid for a folder", err)
	}
}
