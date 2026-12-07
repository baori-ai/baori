package conformance_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/conformance"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

func compileProtocol(t *testing.T, name string) *schema.Schema {
	t.Helper()
	docs := [][]byte{contractFile(t, "schema/protocol/"+name+".json"), commonSchema(t)}
	for _, other := range protocolNames() {
		if other != name {
			docs = append(docs, contractFile(t, "schema/protocol/"+other+".json"))
		}
	}
	compiled, err := schema.CompileWithFormats("", docs...)
	if err != nil {
		t.Fatalf("compiling %s: %v", name, err)
	}
	return compiled
}

func decodeAny(t *testing.T, data []byte) any {
	t.Helper()
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func roundTrip(t *testing.T, name string, into any) {
	t.Helper()
	roundTripAs(t, name, name, into)
}

// roundTripAs round-trips the named sample through a Go value against the named protocol schema.
func roundTripAs(t *testing.T, sampleName, name string, into any) {
	t.Helper()
	sample := contractFile(t, "conformance/samples/"+sampleName+".json")
	decoder := json.NewDecoder(bytes.NewReader(sample))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		t.Errorf("%s: the Go type cannot hold the schema sample: %v", name, err)
		return
	}
	marshalled, err := json.Marshal(into)
	if err != nil {
		t.Fatal(err)
	}
	if problems := compileProtocol(t, name).Validate(decodeAny(t, marshalled)); len(problems) > 0 {
		t.Errorf("%s: the marshalled Go value breaks the schema: %v", name, problems)
	}
	if got, want := decodeAny(t, marshalled), withoutZeroRefusals(decodeAny(t, sample)); !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %s after a round trip, want %s", name, marshalled, sample)
	}
}

// withoutZeroRefusals drops a zero release, policy or approval refusal count from an observed-state sample, since
// the Go type leaves those three out when zero, as observed-state 1.1.0 allows.
func withoutZeroRefusals(value any) any {
	object, _ := value.(map[string]any)
	refusals, _ := object["refusals"].(map[string]any)
	for _, class := range []string{"release", "policy", "approval"} {
		if n, ok := refusals[class].(float64); ok && n == 0 {
			delete(refusals, class)
		}
	}
	return value
}

func goTypeDirs() map[string][]string {
	return map[string][]string{
		"desired-state":       {egretDir},
		"permission-snapshot": {egretDir},
		"sync-call":           {egretDir},
		"sync-reply":          {egretDir},
		"observed-state":      {egretDir, "egret/observe"},
		"key-rotation":        {egretDir},
		"trusted-root":        {egretDir, "dsse/keyless"},
		"identity-statement":  {"callers/egret"},
		"confirmation":        {"callers/stepup"},
	}
}

func checkSchemaTypes(t *testing.T, scan *scanner, name string) {
	t.Helper()
	var candidates []goStruct
	for _, dir := range goTypeDirs()[name] {
		found, _ := scan.structs(filepath.Join(internalDir, dir))
		candidates = append(candidates, found...)
	}
	if len(candidates) == 0 {
		t.Errorf("%s: none of runtime/internal/%v holds Go types yet", name, goTypeDirs()[name])
	}
	for _, shape := range objectShapes(t, contractFile(t, "schema/protocol/"+name+".json")) {
		if problem := matchShape(shape, candidates); problem != "" {
			t.Errorf("%s %s", name, problem)
		}
	}
	extra, _ := decodeAny(t, contractFile(t, "conformance/samples/"+name+".json")).(map[string]any)
	extra["extra"] = true
	if len(compileProtocol(t, name).Validate(extra)) == 0 {
		t.Errorf("%s: got an extra field accepted, want it refused", name)
	}
}

// @obligation AC-48 AC-53
func TestGoTypesMatchProtocolSchemas(t *testing.T) {
	scan := &scanner{parsed: map[string]map[string]rawStruct{}}
	for _, name := range protocolNames() {
		t.Run(name, func(t *testing.T) {
			checkSchemaTypes(t, scan, name)
		})
	}
	t.Run("egret values round trip", func(t *testing.T) {
		roundTrip(t, "desired-state", &egret.DesiredState{})
		roundTrip(t, "permission-snapshot", &egret.PermissionSnapshot{})
		roundTrip(t, "sync-call", &egret.SyncBody{})
		roundTrip(t, "sync-reply", &egret.Reply{})
		roundTrip(t, "observed-state", &egret.ObservedState{})
		roundTrip(t, "key-rotation", &egret.KeyRotation{})
	})
}

// @obligation AC-04
// AC-04: the new samples (an observed state with the server origin and name, environments counted and a failed
// release's code, and a sync reply carrying licences) round-trip through the Go types, and the Go values are valid.
func TestAC04TheNewSamplesRoundTripThroughTheGoTypes(t *testing.T) {
	var observed egret.ObservedState
	roundTripAs(t, "observed-state-server-identity", "observed-state", &observed)
	if err := observed.Valid(); err != nil {
		t.Errorf("got the server identity sample refused, %v, want it valid", err)
	}
	if observed.ServerOrigin == "" || observed.ServerName == "" || observed.TrustPolicy.Counts.Environments != 3 {
		t.Errorf("got %+v, want the origin, the name and three environments", observed)
	}
	var reply egret.Reply
	roundTripAs(t, "sync-reply-licences", "sync-reply", &reply)
	if len(reply.Licences) == 0 {
		t.Error("got no licences, want the sample's licences held")
	}
	bad, err := egret.ReadObserved(contractFile(t, "conformance/samples/fail/observed-state-origin-with-path.json"))
	if err == nil {
		err = bad.Valid()
	}
	if err == nil {
		t.Error("got an origin with a path accepted, want it refused")
	}
}

type refusalCase struct {
	name string
	raw  string
	want conformance.Verdict
}

// refusalCases are one case per verdict, code and class the runner gives, over a kit signed by s.
func refusalCases(t *testing.T, s signed, base map[string]any) []refusalCase {
	t.Helper()
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	accept := conformance.Verdict{Verdict: conformance.Accept}
	refuse := func(code, class string) conformance.Verdict {
		return conformance.Verdict{Verdict: conformance.Refuse, Code: code, Class: class}
	}
	return []refusalCase{
		{"accepted", s.envelope(t, base), accept},
		{"not an envelope", "one.two", refuse("malformed-envelope", conformance.ClassSignature)},
		{"a JWS", "e30.e30.c2ln", refuse("jws-refused", conformance.ClassSignature)},
		{
			"unknown keyid", signWith(t, other, "other", dsse.PayloadTypeC9DesiredState, base),
			refuse("wrong-key", conformance.ClassSignature),
		},
		{
			"another payload type", signWith(t, s.key, "k", dsse.PayloadTypeC9PermissionSnapshot, base),
			refuse("wrong-payload-type", conformance.ClassSignature),
		},
		{"not an object", s.envelope(t, "text"), refuse("document-shape", conformance.ClassDocument)},
		{"extra field", s.envelope(t, with(base, "extra", true)), refuse("document-shape", conformance.ClassDocument)},
		{
			"expired", s.envelope(t, with(base, "expires_at", "2026-11-25T14:58:59Z")),
			refuse("document-window", conformance.ClassDocument),
		},
		{"issued ahead", s.envelope(t, with(with(base, "issued_at", "2026-11-25T15:01:01Z"), "expires_at",
			"2026-11-25T15:30:00Z")), refuse("document-window", conformance.ClassDocument)},
		{
			"off list", s.envelope(t, with(base, "actions", []string{"shell"})),
			refuse("action-off-list", conformance.ClassAction),
		},
		{
			"replay", s.envelope(t, with(base, "nonce", "SeenNonceSeenNonce000a")),
			refuse("document-replay", conformance.ClassReplay),
		},
		{"older", s.envelope(t, with(base, "sequence", 5)), refuse("document-older", conformance.ClassDocument)},
	}
}

// statementSchema compiles protocol/egret-statement.json with the schemas it refers to, through the JSON Schema
// checker the contract package uses, since it names keywords (maxProperties, propertyNames) the runtime's own checker
// does not hold.
func statementSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	compiler := jsonschema.NewCompiler()
	for _, name := range []string{
		"schema/common.json", "schema/protocol/permission-snapshot.json", "schema/protocol/identity-statement.json",
		"schema/protocol/egret-statement.json",
	} {
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(contractFile(t, name)))
		if err != nil {
			t.Fatal(err)
		}
		id, _ := doc.(map[string]any)["$id"].(string)
		if err := compiler.AddResource(id, doc); err != nil {
			t.Fatal(err)
		}
	}
	compiled, err := compiler.Compile("https://baori.ai/schema/protocol/egret-statement.json")
	if err != nil {
		t.Fatalf("compiling egret-statement: %v", err)
	}
	return compiled
}

// @obligation UE-14
// AC-18: the Go EgretStatement holds the schema sample with no unknown field, marshals back to the same document the
// schema accepts, and the schema refuses an extra field, so the statement carries no release digest, calls or desired
// state.
func TestUE14TheEgretStatementMatchesItsSchema(t *testing.T) {
	compiled := statementSchema(t)
	sample := contractFile(t, "conformance/samples/egret-statement.json")
	var statement egret.EgretStatement
	decoder := json.NewDecoder(bytes.NewReader(sample))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&statement); err != nil {
		t.Fatalf("the Go type cannot hold the sample: %v", err)
	}
	marshalled, err := json.Marshal(statement)
	if err != nil {
		t.Fatal(err)
	}
	if err := compiled.Validate(decodeAny(t, marshalled)); err != nil {
		t.Fatalf("the marshalled Go value breaks the schema: %v", err)
	}
	if got, want := decodeAny(t, marshalled), decodeAny(t, sample); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s after a round trip, want %s", marshalled, sample)
	}
	for _, field := range []string{"release_digest", "calls", "desired"} {
		extra, _ := decodeAny(t, sample).(map[string]any)
		extra[field] = "x"
		if compiled.Validate(extra) == nil {
			t.Errorf("got a statement carrying %s accepted, want it refused", field)
		}
	}
}
