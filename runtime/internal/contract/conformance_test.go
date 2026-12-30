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

const (
	conformanceDir = "../../../packages/contract/conformance"
	passSide       = "pass"
	failSide       = "fail"
)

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

// verdict checks one fixture file with one checker and returns whether the schema accepted it. A trust policy's
// writer verdict also holds the C10 rules beside the schema, and a gate request's its window; a reader reads by the
// schema alone.
func verdict(t *testing.T, c *Checker, name string, raw []byte) bool {
	t.Helper()
	if name == "common" {
		var f commonFixture
		if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&f); err != nil {
			t.Fatalf("the common fixture is not {def, value}: %v", err)
		}
		return c.Check(name, f.Def, f.Value) == nil
	}
	if c.CheckBytes(name, "", raw) != nil {
		return false
	}
	return c.kind != Writer || rulesBeside(t, name, raw)
}

func rulesBeside(t *testing.T, name string, raw []byte) bool {
	t.Helper()
	switch name {
	case "trust-policy":
		var policy TrustPolicy
		decodeAccepted(t, raw, &policy)
		return len(PolicyRuleProblems(policy)) == 0
	case gateRequest:
		var request GateRequest
		decodeAccepted(t, raw, &request)
		_, _, ok := request.Window()
		return ok
	}
	return true
}

func decodeAccepted(t *testing.T, raw []byte, into any) {
	t.Helper()
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("a document the schema accepts must decode: %v", err)
	}
}

// @obligation AC-7
// @obligation AC-9
// @obligation AC-34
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
		for _, side := range []string{passSide, failSide} {
			for _, file := range fixtures(t, name, side) {
				total++
				runFixture(t, checkers, name, side, file)
			}
		}
	}
	if total < 140 {
		t.Errorf("ran %d fixtures, want every one in packages/contract/conformance", total)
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
		if side == passSide && (!want.Writer || !want.Reader) {
			t.Fatalf("a pass fixture must expect both to accept: %s", expectFile)
		}
		if side == failSide && want.Writer {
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

// researchExamples are the research examples of the seven contracts, committed as pass fixtures; the TS test
// 'AC-7: the seven schemas validate their research examples' validates the same list.
func researchExamples() [][2]string {
	const example, request = "example", "request"
	return [][2]string{
		{"release", "image-target"},
		{"release", "source-target"},
		{"trust-policy", example},
		{"state", example},
		{"case", example},
		{"receipt", example},
		{"source-upload", request},
		{"approval-statement", "train-of-three"},
		{"policy-upload", request},
		{"case-test", "frozen"},
		{"attack-library", "baori-attacks"},
		{"signer-helper", "sign-request"},
		{"project", "project"},
		{"people-map", "two-people"},
		{"erase-request", request},
		{"people-document", "two-people"},
		{"desired-upload", request},
		{"rollback-request", request},
		{"view-link", "names"},
		{"pull-request", "pull"},
		{"run-log-read", "read"},
		{"run-log", "test-env"},
		{"environments", "branches-and-tags"},
		{"licence", "thirty-days"},
		{"erase-receipt", "subject-everywhere"},
		{"draft", "refund-helper"},
		{"code-settings", "refund-agent"},
		{"config-version", "first-version"},
		{"enrol-request", "origin-and-name"},
		{configUpload, "signed-config"},
		{"location-request", "staging-and-production"},
		{locationUpload, "attach-environment"},
		{"slice-policy", "default"},
		{gateRequest, "sleep-set"},
		{gateUpload, "ask-operation"},
		{"pinned-runs", "one-version"},
	}
}

// @obligation AC-8
func TestResearchExamplesValidate(t *testing.T) {
	for _, kind := range []Kind{Writer, Reader} {
		c, err := New(kind)
		if err != nil {
			t.Fatalf("the %s schemas must compile with santhosh-tekuri/jsonschema: %v", kind, err)
		}
		for _, example := range researchExamples() {
			file := filepath.Join(conformanceDir, example[0], "pass", example[1]+".json")
			if err := c.CheckBytes(example[0], "", readFile(t, file)); err != nil {
				t.Errorf("the %s schema refused the research example %s/%s: %v", kind, example[0], example[1], err)
			}
		}
	}
	covered := map[string]bool{"common": true}
	for _, example := range researchExamples() {
		covered[example[0]] = true
	}
	for _, name := range Names() {
		if !covered[name] {
			t.Errorf("the %s contract has no research example in this test", name)
		}
	}
}

// @obligation AC-6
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

// TestTheEgretChainContractsAreCheckedInGo proves the new and bumped schemas in Go: a two-release train passes and an
// empty one fails, a policy body over 256 KiB fails, and a helper reply is checked on its own definition.
//
// @obligation AC-34
func TestTheEgretChainContractsAreCheckedInGo(t *testing.T) {
	c, err := New(Writer)
	if err != nil {
		t.Fatal(err)
	}
	statement := func(releases string) []byte {
		return []byte(`{"schema_version":"1.0.0","doc_type":"baori.approval-statement",` +
			`"application":"P-01M8A2B3C4D5E6F7G8H9J0K1M2","environment":"production","sequence":2,` +
			`"issued_at":"2026-11-25T14:57:56Z","policy_digest":"sha256:` + strings.Repeat("a", 64) + `",` +
			`"releases":[` + releases + `]}`)
	}
	train := `"sha256:` + strings.Repeat("b", 64) + `","sha256:` + strings.Repeat("c", 64) + `"`
	if err := c.CheckBytes("approval-statement", "", statement(train)); err != nil {
		t.Errorf("a train of two must pass: %v", err)
	}
	if c.CheckBytes("approval-statement", "", statement("")) == nil {
		t.Error("an empty train must fail")
	}
	upload := `{"digest":"sha256:` + strings.Repeat("a", 64) + `",` +
		`"content_type":"application/vnd.dev.sigstore.bundle.v0.3+json","content_length":262145}`
	if c.CheckBytes(policyUpload, "", []byte(upload)) == nil {
		t.Error("a policy body over 256 KiB must fail")
	}
	reply := `{"ok":false,"code":"cancelled","sentence":"Confirm on the device and run it again."}`
	if err := c.CheckBytes("signer-helper", "reply", []byte(reply)); err != nil {
		t.Errorf("a refused reply must pass the reply definition: %v", err)
	}
	request := `{"protocol":1,"op":"public-key","key_id":"k1"}`
	if c.CheckBytes("signer-helper", "reply", []byte(request)) == nil {
		t.Error("a request is not a reply")
	}
}
