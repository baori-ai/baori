package contract

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// unblockNames are the contracts the Egret unblock change adds to this package.
func unblockNames() []string {
	return []string{"code-settings", "config-version", "enrol-request", configUpload, "location-request", locationUpload}
}

func checkers(t *testing.T) map[Kind]*Checker {
	t.Helper()
	out := map[Kind]*Checker{}
	for _, kind := range []Kind{Writer, Reader} {
		c, err := New(kind)
		if err != nil {
			t.Fatalf("the %s schemas must compile: %v", kind, err)
		}
		out[kind] = c
	}
	return out
}

// wantVerdict checks raw against name and def with both schemas and reports any that does not give want.
func wantVerdict(t *testing.T, c map[Kind]*Checker, name, def string, raw []byte, want bool, label string) {
	t.Helper()
	for kind, checker := range c {
		err := checker.CheckBytes(name, def, raw)
		if (err == nil) != want {
			t.Errorf("%s: the %s %s schema accepted=%v, want %v: %v", label, kind, name, err == nil, want, err)
		}
	}
}

// TestAC01EnrolRequestOriginAndNameInGo runs the enrol-request fixtures in Go: the same optional server_origin and
// server_name pair as observed state passes, an origin with a path and a name without an origin fail, and a pass
// fixture decodes into the generated EnrolRequest.
//
// @obligation AC-01
func TestAC01EnrolRequestOriginAndNameInGo(t *testing.T) {
	c := checkers(t)
	dir := filepath.Join(conformanceDir, "enrol-request")
	for _, name := range []string{"origin-and-name", "no-identity"} {
		wantVerdict(t, c, "enrol-request", "", readFile(t, filepath.Join(dir, "pass", name+".json")), true, name)
	}
	for _, name := range []string{"origin-with-path", "name-without-origin"} {
		wantVerdict(t, c, "enrol-request", "", readFile(t, filepath.Join(dir, "fail", name+".json")), false, name)
	}
	var request EnrolRequest
	decoder := json.NewDecoder(bytes.NewReader(readFile(t, filepath.Join(dir, "pass", "origin-and-name.json"))))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		t.Fatalf("the pass fixture does not decode into EnrolRequest: %v", err)
	}
	if request.ServerOrigin == nil || request.ServerName == nil {
		t.Errorf("got origin %v and name %v, want both set from the fixture", request.ServerOrigin, request.ServerName)
	}
	hostile := []string{"https://a.example/", "https://a.example/p", "http://a.example", "https://u@a.example"}
	for _, origin := range hostile {
		doc := `{"code":"abc","public_key":"AAAA","server_origin":"` + origin + `"}`
		wantVerdict(t, c, "enrol-request", "", []byte(doc), false, origin)
	}
}

// TestAC02GoCopiesEqualPackagesContractAndNamesListTheNewSchemas proves the byte copies of the new schemas equal
// packages/contract and that Names lists them, and never a conformance folder that is not a contract.
//
// @obligation AC-02
func TestAC02GoCopiesEqualPackagesContractAndNamesListTheNewSchemas(t *testing.T) {
	names := Names()
	for _, name := range unblockNames() {
		if !slices.Contains(names, name) {
			t.Errorf("Names does not list %s", name)
		}
		for kind, dir := range map[Kind]string{Writer: "schema", Reader: "reader"} {
			source := readFile(t, filepath.Join("../../../packages/contract", dir, name+".json"))
			copied, err := schemaFiles.ReadFile("schemas/" + string(kind) + "/" + name + ".json")
			if err != nil || !bytes.Equal(source, copied) {
				t.Errorf("the %s %s copy differs from packages/contract; run go generate: %v", kind, name, err)
			}
		}
	}
	for _, folder := range []string{"settings-classify", "settings-fit", "samples"} {
		if slices.Contains(names, folder) {
			t.Errorf("Names walks the conformance folder %s, which is not a contract", folder)
		}
	}
}

// TestAC02ViewLinkPurposesInGo checks the compare and samples purposes pass and the retired changes purpose fails.
//
// @obligation AC-02
func TestAC02ViewLinkPurposesInGo(t *testing.T) {
	c := checkers(t)
	link := string(readFile(t, filepath.Join(conformanceDir, "view-link", "pass", "names.json")))
	with := func(purpose string) []byte {
		return []byte(strings.Replace(link, `"purpose": "names"`, `"purpose": "`+purpose+`"`, 1))
	}
	wantVerdict(t, c, "view-link", "", with("compare"), true, "compare")
	wantVerdict(t, c, "view-link", "", with("samples"), true, "samples")
	wantVerdict(t, c, "view-link", "", with("changes"), false, "changes")
}

// TestAC02NewRoadsInGo checks the config road request and the location answer in Go: a body over its limit fails, and
// a location answer carrying a memory key fails in both schemas.
//
// @obligation AC-02
func TestAC02NewRoadsInGo(t *testing.T) {
	c := checkers(t)
	request := `{"environment":"staging","content_type":"application/vnd.dev.sigstore.bundle.v0.3+json"`
	wantVerdict(t, c, configUpload, "", []byte(request+`}`), true, "config request")
	if c[Writer].CheckBytes(configUpload, "", []byte(request+`,"content_length":262145}`)) == nil {
		t.Error("a config body over 256 KiB must fail")
	}
	answer := `{"location":"eu-main","resources":[{"kind":"secrets-path","name":"baori/staging"}]`
	wantVerdict(t, c, locationUpload, "LocationAnswer", []byte(answer+`}`), true, "location answer")
	wantVerdict(t, c, locationUpload, "LocationAnswer", []byte(answer+`,"memory_key":"c2VjcmV0"}`), false, "memory key")
	for _, def := range []string{"ConfigAnswer", "Refusal"} {
		if c[Writer].CheckBytes(configUpload, def, []byte(`{}`)) == nil {
			t.Errorf("an empty %s must fail", def)
		}
	}
}
