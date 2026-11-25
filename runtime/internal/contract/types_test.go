package contract

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// @obligation AC-9
func TestCommittedTypesEqualAFreshRunOfTheGenerator(t *testing.T) {
	out := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext( //nolint:gosec // fixed arguments, a temp path
		ctx, "go", "run", "./gen", "-dir", out)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the generator failed: %v\n%s", err, output)
	}
	fresh := generatedIn(t, out)
	committed := generatedIn(t, ".")
	if strings.Join(fresh, " ") != strings.Join(committed, " ") {
		t.Errorf("the generated files are %v, the committed ones %v; run go generate in runtime/internal/contract", fresh,
			committed)
	}
	for _, name := range fresh {
		if !bytes.Equal(readFile(t, filepath.Join(out, name)), readFile(t, name)) {
			t.Errorf("%s is out of date; run go generate in runtime/internal/contract and commit it", name)
		}
	}
}

func generatedIn(t *testing.T, dir string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "types*_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range names {
		names[i] = filepath.Base(name)
	}
	return names
}

// @obligation AC-9
func TestAPassFixtureDecodesIntoTheGeneratedTypes(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(conformanceDir, "release", "pass", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, ".expect.json") {
			continue
		}
		var release Release
		if err := json.Unmarshal(readFile(t, file), &release); err != nil {
			t.Fatalf("%s does not decode into Release: %v", file, err)
		}
		if release.SchemaVersion == "" || release.Sequence < 1 {
			t.Errorf("%s decoded to an empty release: %+v", file, release)
		}
	}
}

func TestGeneratedFileHeaderMarksItGenerated(t *testing.T) {
	raw := readFile(t, "types_gen.go")
	if !bytes.HasPrefix(raw, []byte("// Code generated")) {
		t.Error("types_gen.go must start with the Code generated header")
	}
	if _, err := os.Stat("gen/main.go"); err != nil {
		t.Errorf("the generator is missing: %v", err)
	}
}

// @obligation AC-13
func TestGeneratorFailsClosed(t *testing.T) {
	dir := t.TempDir()
	for _, name := range Names() {
		body := `{"$defs":{}}`
		if name == "state" {
			body = `{"$defs":{"a":{"type":"string","dependentRequired":{}}}}`
		}
		if err := os.WriteFile(filepath.Join(dir, name+".json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext( //nolint:gosec // fixed arguments, temp paths
		ctx, "go", "run", "./gen", "-in", dir, "-dir", out)
	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("the generator must fail on a keyword it does not know")
	}
	if !bytes.Contains(output, []byte("dependentRequired")) {
		t.Errorf("the failure must name the keyword, got %s", output)
	}
	if written := generatedIn(t, out); len(written) != 0 {
		t.Errorf("the generator must write nothing when it fails, wrote %v", written)
	}
}
