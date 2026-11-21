package conformance_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/conformance"
	"github.com/baori-ai/baori/runtime/internal/schema"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const contractDir = "../../../../packages/contract"

const egretDir = "egret"

func protocolNames() []string {
	return []string{
		"desired-state", "permission-snapshot", "sync-call", "sync-reply", "observed-state", "identity-statement",
		"confirmation", "calls-list",
	}
}

func contractFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS(contractDir), name)
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return data
}

func desiredSchema(t *testing.T) []byte {
	t.Helper()
	return contractFile(t, "schema/protocol/desired-state.json")
}

// @obligation AC-49
func TestKitVerdicts(t *testing.T) {
	runner, kit, err := conformance.NewRunner(contractFile(t, "conformance/kit.json"), desiredSchema(t))
	if err != nil {
		t.Fatalf("got %v, want the kit read", err)
	}
	if len(kit.Cases) != 5 {
		t.Fatalf("got %d cases, want 5", len(kit.Cases))
	}
	for _, one := range kit.Cases {
		t.Run(one.Name, func(t *testing.T) {
			got := runner.Check(one.Token())
			want := conformance.Verdict{Verdict: one.Verdict, Code: one.Code}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

type signed struct {
	key *ecdsa.PrivateKey
	kit []byte
}

func newSigned(t *testing.T) signed {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding.EncodeToString
	kit := map[string]any{
		"contract_version": "1", "now": 1795000000, "last_iat": 1794990000,
		"keys": map[string]any{"keys": []map[string]string{{
			"kid": "k", "kty": "EC", "crv": "P-256", "x": enc(point[1:33]), "y": enc(point[33:]),
		}}},
	}
	data, _ := json.Marshal(kit)
	return signed{key: key, kit: data}
}

func (s signed) token(t *testing.T, claims any) string {
	t.Helper()
	token, err := signing.SignJWT(s.key, "k", claims)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func samplePayload(t *testing.T) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(contractFile(t, "conformance/samples/desired-state.json"), &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func with(payload map[string]any, key string, value any) map[string]any {
	out := map[string]any{}
	for k, v := range payload {
		out[k] = v
	}
	if value == nil {
		delete(out, key)
	} else {
		out[key] = value
	}
	return out
}

// @obligation AC-49
func TestRunnerRefusalClasses(t *testing.T) {
	s := newSigned(t)
	runner, _, err := conformance.NewRunner(s.kit, desiredSchema(t))
	if err != nil {
		t.Fatal(err)
	}
	base := samplePayload(t)
	accept := conformance.Verdict{Verdict: conformance.Accept}
	refuse := func(code string) conformance.Verdict {
		return conformance.Verdict{Verdict: conformance.Refuse, Code: code}
	}
	cases := []struct {
		name  string
		token string
		want  conformance.Verdict
	}{
		{"accepted", s.token(t, base), accept},
		{"no window", s.token(t, with(with(base, "exp", nil), "nbf", nil)), accept},
		{"not a token", "one.two", refuse(conformance.CodeSignature)},
		{"unknown kid", unknownKid(t, base), refuse(conformance.CodeSignature)},
		{"not json", s.token(t, "text"), refuse(conformance.CodeDocument)},
		{"extra field", s.token(t, with(base, "extra", true)), refuse(conformance.CodeDocument)},
		{"expired", s.token(t, with(base, "exp", 1794999999)), refuse(conformance.CodeDocument)},
		{"not yet", s.token(t, with(base, "nbf", 1795000001)), refuse(conformance.CodeDocument)},
		{"off list", s.token(t, with(base, "actions", []string{"shell"})), refuse(conformance.CodeAction)},
		{"replay", s.token(t, with(base, "iat", 1794990000)), refuse(conformance.CodeReplay)},
		{"older", s.token(t, with(base, "iat", 1794980000)), refuse(conformance.CodeDocument)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := runner.Check(c.token); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func unknownKid(t *testing.T, claims any) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	token, err := signing.SignJWT(key, "other", claims)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestNewRunnerRefusesAnUnreadableKit(t *testing.T) {
	good := newSigned(t).kit
	cases := []struct {
		name         string
		kit, desired []byte
	}{
		{"kit not json", []byte("{"), desiredSchema(t)},
		{"keys not a set", []byte(`{"keys":7}`), desiredSchema(t)},
		{"no keys", []byte(`{"keys":{"keys":[]}}`), desiredSchema(t)},
		{"schema unreadable", good, []byte(`{"type":"object","contains":{}}`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := conformance.NewRunner(c.kit, c.desired); !errors.Is(err, conformance.ErrKit) {
				t.Errorf("got %v, want ErrKit", err)
			}
		})
	}
}

func compileProtocol(t *testing.T, name string) *schema.Schema {
	t.Helper()
	docs := [][]byte{contractFile(t, "schema/protocol/"+name+".json")}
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
	sample := contractFile(t, "conformance/samples/"+name+".json")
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
	if got, want := decodeAny(t, marshalled), decodeAny(t, sample); !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %s after a round trip, want %s", name, marshalled, sample)
	}
}

func goTypeDirs() map[string][]string {
	return map[string][]string{
		"desired-state":       {egretDir},
		"permission-snapshot": {egretDir},
		"sync-call":           {egretDir},
		"sync-reply":          {egretDir},
		"observed-state":      {egretDir, "egret/observe"},
		"identity-statement":  {"callers/egret"},
		"confirmation":        {"callers/stepup", "callers/egret"},
		"calls-list":          {"peers"},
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

// @obligation AC-48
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
	})
}
