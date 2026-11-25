package contract

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

const conformanceDir = "../../../packages/contract/conformance"

type expectation struct {
	Writer bool    `json:"writer"`
	Reader bool    `json:"reader"`
	Rule   *string `json:"rule"`
	Code   *string `json:"code"`
}

type commonFixture struct {
	Def   string `json:"def"`
	Value any    `json:"value"`
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path) //nolint:gosec // a fixed fixture directory of this repository
	if err != nil {
		t.Fatalf("the fixture %s cannot be read: %v", path, err)
	}
	return raw
}

// verdict checks one fixture file with one checker and returns whether the schema accepted it.
func verdict(t *testing.T, c *Checker, name string, raw []byte) bool {
	t.Helper()
	if name != "common" {
		return c.CheckBytes(name, "", raw) == nil
	}
	var f commonFixture
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&f); err != nil {
		t.Fatalf("the common fixture is not {def, value}: %v", err)
	}
	return c.Check(name, f.Def, f.Value) == nil
}

// @obligation AC-7
// @obligation AC-9
// @obligation AC-10
// @obligation AC-11
// @obligation AC-12
func TestEveryConformanceFixtureGetsItsExpectedWriterAndReaderResult(t *testing.T) {
	checkers := map[Kind]*Checker{}
	for _, kind := range []Kind{Writer, Reader} {
		c, err := New(kind)
		if err != nil {
			t.Fatalf("the %s schemas must compile: %v", kind, err)
		}
		checkers[kind] = c
	}
	total := 0
	for _, name := range Names() {
		for _, side := range []string{"pass", "fail"} {
			for _, file := range fixtures(t, name, side) {
				total++
				runFixture(t, checkers, name, side, file)
			}
		}
	}
	if total < 80 {
		t.Errorf("ran %d fixtures, want every one of the 86 in packages/contract/conformance", total)
	}
}

// fixtures lists the fixture files of one contract and side, without their expect files.
func fixtures(t *testing.T, name, side string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(conformanceDir, name, side, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures for %s/%s: %v", name, side, err)
	}
	var out []string
	for _, file := range files {
		if !strings.HasSuffix(file, ".expect.json") {
			out = append(out, file)
		}
	}
	return out
}

func runFixture(t *testing.T, checkers map[Kind]*Checker, name, side, file string) {
	t.Helper()
	t.Run(name+"/"+side+"/"+strings.TrimSuffix(filepath.Base(file), ".json"), func(t *testing.T) {
		var want expectation
		expectFile := strings.TrimSuffix(file, ".json") + ".expect.json"
		if err := json.Unmarshal(readFile(t, expectFile), &want); err != nil {
			t.Fatalf("the expect file %s is not valid: %v", expectFile, err)
		}
		if side == "pass" && (!want.Writer || !want.Reader) {
			t.Fatalf("a pass fixture must expect both to accept: %s", expectFile)
		}
		if side == "fail" && want.Writer {
			t.Fatalf("a fail fixture must expect the writer to refuse: %s", expectFile)
		}
		raw := readFile(t, file)
		if got := verdict(t, checkers[Writer], name, raw); got != want.Writer {
			t.Errorf("writer schema accepted=%v, want %v", got, want.Writer)
		}
		if got := verdict(t, checkers[Reader], name, raw); got != want.Reader {
			t.Errorf("reader schema accepted=%v, want %v", got, want.Reader)
		}
	})
}

func TestEmbeddedCopiesMatchPackagesContract(t *testing.T) {
	sources := map[Kind]string{Writer: "schema", Reader: "reader"}
	for kind, dir := range sources {
		for _, name := range Names() {
			source := readFile(t, filepath.Join("../../../packages/contract", dir, name+".json"))
			copied, err := schemaFiles.ReadFile("schemas/" + string(kind) + "/" + name + ".json")
			if err != nil {
				t.Fatalf("the %s %s copy is missing: %v", kind, name, err)
			}
			if !bytes.Equal(source, copied) {
				t.Errorf("the %s %s copy differs from packages/contract/%s; run go generate in runtime/internal/contract",
					kind, name, dir)
			}
		}
	}
}

func TestAnUnknownContractOrKindIsRefused(t *testing.T) {
	if _, err := New(Kind("both")); err == nil {
		t.Error("an unknown kind must be refused")
	}
	c, err := New(Writer)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Check("nothing", "", nil); err == nil {
		t.Error("an unknown contract must be refused")
	}
	if err := c.CheckBytes("release", "", []byte("{")); err == nil {
		t.Error("bytes that are not JSON must be refused")
	}
}

func TestASchemaSetThatIsBrokenIsRefusedWithTheFix(t *testing.T) {
	const commonPath = "schemas/writer/common.json"
	good := `{"$id":"https://example.com/x/v1.json","$defs":{"x":{"type":"string"}}}`
	cases := map[string]fstest.MapFS{
		"missing":       {},
		"not JSON":      {commonPath: {Data: []byte("{")}},
		"not an object": {commonPath: {Data: []byte("[]")}},
		"no id":         {commonPath: {Data: []byte("{}")}},
		"duplicate id": {
			commonPath:                    {Data: []byte(good)},
			"schemas/writer/release.json": {Data: []byte(good)},
		},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := newFrom(files, Writer); err == nil {
				t.Error("a broken schema set must be refused")
			}
		})
	}
}

func TestADefinitionThatDoesNotExistCannotBeCompiled(t *testing.T) {
	c, err := New(Writer)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Check("common", "nothing", "x"); err == nil {
		t.Error("a missing definition must be an error")
	}
}
