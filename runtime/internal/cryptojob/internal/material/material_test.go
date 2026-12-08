package material_test

import (
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/internal/material"
)

const materialPath = "github.com/baori-ai/baori/runtime/internal/cryptojob/internal/material"

// @obligation AC-60
// TestOnlyTheKeyStoreAndTheExportImportMaterial proves no other runtime package can read a key's material for export:
// every Go file under runtime/ that imports the material package sits in the key store, which seals a key's material,
// or the export, which opens it.
func TestOnlyTheKeyStoreAndTheExportImportMaterial(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	allowed := map[string]bool{"internal/cryptojob/keystore": true, "internal/cryptojob/export": true}
	found := importers(t, root)
	if len(found) == 0 {
		t.Fatal("no package imports the material package; the walk read the wrong folder")
	}
	for _, path := range found {
		rel, _ := filepath.Rel(root, filepath.Dir(path))
		if !allowed[filepath.ToSlash(rel)] {
			t.Errorf("%s imports the key material package; only the key store and the export may", path)
		}
	}
}

// importers lists every Go file under root, this package's own tests aside, that imports the material package.
func importers(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "material_test.go") {
			return err
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range parsed.Imports {
			if imported, _ := strconv.Unquote(spec.Path.Value); imported == materialPath {
				found = append(found, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// @obligation AC-60
// TestHeldMaterialIsACopyAndNeverPrinted proves Hold and Open give copies and no print verb shows the bytes.
func TestHeldMaterialIsACopyAndNeverPrinted(t *testing.T) {
	source := []byte("fake key material, 32 bytes long")
	held := material.Hold(source)
	source[0] = 'X'
	opened := material.Open(held)
	opened[1] = 'Y'
	if !bytes.Equal(material.Open(held), []byte("fake key material, 32 bytes long")) {
		t.Fatal("a change to the source or to an opened copy reached the held material")
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x", "%q"} {
		if got := fmt.Sprintf(verb, held); strings.Contains(got, "fake") || strings.Contains(got, "66616b65") {
			t.Fatalf("%s printed the material: %s", verb, got)
		}
	}
}
