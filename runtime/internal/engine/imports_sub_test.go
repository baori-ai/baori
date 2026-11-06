package engine_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func importsOf(t *testing.T, file string) []string {
	t.Helper()
	source, err := os.ReadFile(filepath.Clean(file))
	if err != nil {
		t.Fatalf("reading %s: %v", file, err)
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), file, source, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parsing %s: %v", file, err)
	}
	paths := make([]string, 0, len(parsed.Imports))
	for _, spec := range parsed.Imports {
		path, _ := strconv.Unquote(spec.Path.Value)
		paths = append(paths, path)
	}
	return paths
}

func TestTheEngineSubPackagesKeepTheEnginesImportBoundary(t *testing.T) {
	forbidden := []string{
		"net/http",
		"github.com/baori-ai/baori/runtime/internal/store/memory",
		"github.com/baori-ai/baori/runtime/internal/server",
		"github.com/baori-ai/baori/runtime/internal/worker",
	}
	scope, _ := filepath.Glob(filepath.Join("scope", "*.go"))
	check, _ := filepath.Glob(filepath.Join("check", "*.go"))
	files := slices.DeleteFunc(slices.Concat(scope, check), func(file string) bool {
		return strings.HasSuffix(file, "_test.go")
	})
	if len(files) == 0 {
		t.Fatal("no sub-package file was read")
	}
	for _, file := range files {
		for _, path := range importsOf(t, file) {
			if slices.Contains(forbidden, path) {
				t.Errorf("%s imports %s", file, path)
			}
		}
	}
}
