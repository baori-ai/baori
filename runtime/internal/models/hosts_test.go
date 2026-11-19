package models_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/anthropic"
	"github.com/baori-ai/baori/runtime/internal/models/compatible"
)

// modelHosts are the model API hosts no runtime code outside its driver's folder may name, split so this file does
// not name them.
func modelHosts() []string {
	return []string{
		"api." + "openai.com", "api." + "anthropic.com", "generativelanguage." + "googleapis.com",
		"api." + "mistral.ai", "api." + "cohere.com",
	}
}

func rel(root, path string) string {
	found, _ := filepath.Rel(root, path)
	return found
}

// outsideDriver gives the model hosts a file names when it is no file directly inside models/<driver>/.
func outsideDriver(root, path string, text string) []string {
	rel, _ := filepath.Rel(root, path)
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) == 4 && parts[0] == "internal" && parts[1] == "models" {
		return nil
	}
	found := []string{}
	for _, host := range modelHosts() {
		if strings.Contains(text, host) {
			found = append(found, host)
		}
	}
	return found
}

// The scan reads the guard's code, not its tests, which may give a host as a configured address.
func TestAC61NoModelAPIHostIsNamedOutsideItsDriverFolder(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	tree := os.DirFS(root)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		data, err := fs.ReadFile(tree, filepath.ToSlash(rel(root, path)))
		if err != nil {
			return err
		}
		if found := outsideDriver(root, path, string(data)); len(found) > 0 {
			t.Errorf("%s names %v outside runtime/internal/models/<driver>/", path, found)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found := outsideDriver(root, filepath.Join(root, "internal", "engine", "x.go"), "https://"+modelHosts()[0]); len(
		found) != 1 {
		t.Errorf("the scan missed a host outside a driver folder: %v", found)
	}
}

func TestAC62TheAnthropicAndCompatibleDriversHaveNoBackgroundModeSoTheirStepsRunLive(t *testing.T) {
	compat, err := compatible.New("https://models.example.com/v1", "k", nil)
	if err != nil {
		t.Fatal(err)
	}
	drivers := map[string]models.Caller{"the Anthropic driver": anthropic.New("k", nil), "the compatible driver": compat}
	for name, caller := range drivers {
		if _, ok := models.BackgroundOf(caller); ok {
			t.Errorf("%s has a background mode", name)
		}
	}
}
