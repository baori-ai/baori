package storewire_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func TestAC22AStoreFileIsRefusedUnlessItsFolderIsInTheProjectsGitignore(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "storage", "baori.db")
	if err := storewire.CheckIgnored(file); err != nil {
		t.Fatalf("a folder that is no project gave %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := storewire.CheckIgnored(file); err == nil || !strings.Contains(err.Error(), "add the line storage/") {
		t.Fatalf("a project with no .gitignore gave %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("dist\n/storage/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := storewire.CheckIgnored(file); err != nil {
		t.Fatalf("a project ignoring the folder gave %v", err)
	}
}

func TestAC22TheLoopCheckpointsAreKeptInTheStoresTablesOrInThisProcess(t *testing.T) {
	opened, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	if book := storewire.LoopsOf(opened); book == nil {
		t.Fatal("the embedded store gave no checkpoint book")
	}
	if _, ok := storewire.LoopsOf(memory.New()).(*checkpoints.Inside); !ok {
		t.Fatal("a store in memory must keep its checkpoints in this process")
	}
}
