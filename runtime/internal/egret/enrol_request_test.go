package egret

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

func enrolSchema(t *testing.T) *schema.Schema {
	t.Helper()
	compiled, err := schema.CompileWithFormats("", readContract(t, "schema/enrol-request.json"))
	if err != nil {
		t.Fatalf("compiling enrol-request: %v", err)
	}
	return compiled
}

// enrolFixtures reads the enrol-request fixtures of one verdict, by file name, leaving out the expect files.
func enrolFixtures(t *testing.T, verdict string) map[string]EnrolRequest {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(contractRoot, "conformance/enrol-request", verdict, "*.json"))
	if err != nil || len(names) == 0 {
		t.Fatalf("got no %s fixtures: %v", verdict, err)
	}
	out := map[string]EnrolRequest{}
	for _, name := range names {
		if strings.HasSuffix(name, ".expect.json") {
			continue
		}
		raw, err := os.ReadFile(name) //nolint:gosec // a fixed fixture directory of this repository
		if err != nil {
			t.Fatal(err)
		}
		var request EnrolRequest
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			t.Fatalf("%s: the Go type cannot hold it: %v", name, err)
		}
		out[name] = request
	}
	return out
}

// @obligation AC-04
// AC-04: EnrolRequest mirrors enrol-request.json: each pass and fail fixture decodes with no unknown field, and Valid
// agrees with the fixture's verdict and with the schema.
func TestAC04EnrolRequestMirrorsItsFixtures(t *testing.T) {
	compiled := enrolSchema(t)
	for _, verdict := range []string{"pass", "fail"} {
		for name, request := range enrolFixtures(t, verdict) {
			valid := request.Valid() == nil
			accepted := len(compiled.Validate(asJSONValue(t, request))) == 0
			if valid != (verdict == "pass") || accepted != valid {
				t.Errorf("%s: got Valid %v and the schema %v, want %s", name, valid, accepted, verdict)
			}
		}
	}
}

// @obligation AC-04
// AC-04: an enrol request with the origin and name sends both under the contract's names, one without them sends
// neither, and a hostile origin, a name alone or a malformed code or key is refused.
func TestAC04EnrolRequestCarriesOriginAndName(t *testing.T) {
	const code = "enrol-code-1"
	key := pkixBase64(t, newKey(t).Public())
	request := EnrolRequest{
		Code: code, PublicKey: key, Suite: Suite(), ServerOrigin: "https://runtime.acme-shop.example:8443",
		ServerName: "runtime.acme-shop.example:8443",
	}
	raw, _ := json.Marshal(request)
	if request.Valid() != nil ||
		!strings.Contains(string(raw), `"server_origin":"https://runtime.acme-shop.example:8443"`) ||
		!strings.Contains(string(raw), `"server_name":"runtime.acme-shop.example:8443"`) {
		t.Fatalf("got %s, want both fields sent", raw)
	}
	bare := EnrolRequest{Code: code, PublicKey: key, Suite: Suite()}
	raw, _ = json.Marshal(bare)
	if bare.Valid() != nil || strings.Contains(string(raw), "server_") {
		t.Fatalf("got %s, want no identity fields", raw)
	}
	compiled := enrolSchema(t)
	for _, bad := range []EnrolRequest{
		{Code: code, PublicKey: key, ServerOrigin: "https://runtime.acme-shop.example/x"},
		{Code: code, PublicKey: key, ServerOrigin: "http://runtime.acme-shop.example"},
		{Code: code, PublicKey: key, ServerOrigin: "https://someone@runtime.acme-shop.example"},
		{Code: code, PublicKey: key, ServerName: "runtime.acme-shop.example"},
		{Code: "a b", PublicKey: key},
		{Code: code, PublicKey: "not base64!"},
		{Code: code, PublicKey: key, Environment: "Production"},
		{Code: code, PublicKey: key, Suite: Suite(), Proof: "x"},
		{Code: code, PublicKey: key},
		{Code: code, PublicKey: key, Suite: "2026-12"},
	} {
		if bad.Valid() == nil || len(compiled.Validate(asJSONValue(t, bad))) == 0 {
			t.Errorf("got %+v accepted, want it refused by Valid and the schema", bad)
		}
	}
}
