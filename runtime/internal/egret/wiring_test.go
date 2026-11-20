package egret

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func egretImportsNoConnector(t *testing.T) {
	t.Helper()
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("reading the egret package directory: %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		fileImportsNoConnector(t, fset, name)
	}
}

func fileImportsNoConnector(t *testing.T, fset *token.FileSet, name string) {
	t.Helper()
	file, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parsing %s: %v", name, err)
	}
	for _, imp := range file.Imports {
		if strings.Contains(imp.Path.Value, "internal/connector") {
			t.Fatalf("%s imports the vendor connector package: %s", name, imp.Path.Value)
		}
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("reading the working directory: %v", err)
	}
	for i := 0; i < 12; i++ {
		if _, err := os.Stat(filepath.Join(dir, "docs", "instructions", "rules", "module-map.yml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Fatalf("could not find the repo root from the package directory")
	return ""
}

// @obligation AC-24
// AC-24: the egret connector is its own control-plane module with a module-map entry and a docs home, and the package
// imports no symbol from the vendor connector package runtime/internal/connector.
func TestAc24EgretIsItsOwnModule(t *testing.T) {
	egretImportsNoConnector(t)
	root := repoRoot(t)
	mapPath := filepath.Join(root, "docs", "instructions", "rules", "module-map.yml")
	moduleMap, err := fileAt{mapPath}.read()
	if err != nil {
		t.Fatalf("reading the module map: %v", err)
	}
	if !strings.Contains(string(moduleMap), "runtime/internal/egret") {
		t.Fatalf("the module map has no egret control-plane entry")
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "modules", "egret", "index", "summary.md")); err != nil {
		t.Fatalf("the egret connector has no docs home: %v", err)
	}
}

// @obligation AC-29
// AC-29: on one host the runtime-server and connector-runtime profiles are given distinct host ports, so both can run
// at once rather than clashing on port 4317.
func TestAc29ProfilesHaveDistinctHostPorts(t *testing.T) {
	root := repoRoot(t)
	composePath := filepath.Join(root, "docker", "compose.yaml")
	compose, err := fileAt{composePath}.read()
	if err != nil {
		t.Fatalf("reading the compose file: %v", err)
	}
	text := string(compose)
	if strings.Count(text, "'4317:4317'") > 1 {
		t.Fatalf("runtime-server and connector-runtime still share host port 4317")
	}
	if !strings.Contains(text, "'4318:4317'") {
		t.Fatalf("connector-runtime was not given a distinct host port")
	}
}
