package dsse_test

import (
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

const (
	runtimeRoot  = "../.."
	commonSchema = "../../../packages/contract/schema/common.json"
	sigstoreGo   = "github.com/sigstore/sigstore-go"
	signingPkg   = "github.com/baori-ai/baori/runtime/internal/signing"
)

func readCommon(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(commonSchema)
	if err != nil {
		t.Fatalf("reading common.json: %v", err)
	}
	return data
}

func commonEnum(t *testing.T, name string) []string {
	t.Helper()
	var doc struct {
		Defs map[string]struct {
			Enum  []string `json:"enum"`
			XOpen *bool    `json:"x-open"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(readCommon(t), &doc); err != nil {
		t.Fatalf("reading common.json: %v", err)
	}
	def, ok := doc.Defs[name]
	if !ok || len(def.Enum) == 0 {
		t.Fatalf("common.json has no enum at $defs.%s", name)
	}
	if def.XOpen == nil || !*def.XOpen {
		t.Errorf("$defs.%s must be marked x-open true, so a new value is a minor bump", name)
	}
	return def.Enum
}

func strs[T ~string](values ...T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

// @obligation SEAM-go
// @obligation EF-01
// @obligation AC-3
// @obligation UE-04
// @obligation AC-2
func TestPayloadTypesEqualCommonJSON(t *testing.T) {
	got := strs(dsse.PayloadTypeRelease, dsse.PayloadTypeTrustPolicy, dsse.PayloadTypeReceipt,
		dsse.PayloadTypeC9DesiredState, dsse.PayloadTypeC9PermissionSnapshot,
		dsse.PayloadTypeC9SyncCall, dsse.PayloadTypeC9ObservedState, dsse.PayloadTypeC9KeyRotation,
		dsse.PayloadTypeC9TrustedRoot, dsse.PayloadTypeC9IdentityStatement, dsse.PayloadTypeC9Confirmation,
		dsse.PayloadTypeApprovalStatement, dsse.PayloadTypeEraseRequest, dsse.PayloadTypeC9EgretStatement,
		dsse.PayloadTypePeopleDocument, dsse.PayloadTypeRollbackRequest, dsse.PayloadTypeC9ViewLink,
		dsse.PayloadTypePullRequest, dsse.PayloadTypeRunLogRead, dsse.PayloadTypeLicence,
		dsse.PayloadTypeConfigVersion, dsse.PayloadTypeLocationRequest, dsse.PayloadTypeGateRequest,
		dsse.PayloadTypeCryptoExport)
	if want := commonEnum(t, "payloadType"); !slices.Equal(got, want) {
		t.Errorf("payload types:\n got  %q\n want %q (common.json order)", got, want)
	}
}

// @obligation SEAM-go
func TestRefusalCodesEqualCommonJSON(t *testing.T) {
	got := strs(dsse.CodeWrongKey, dsse.CodeChangedBytes, dsse.CodeWrongPayloadType, dsse.CodeTrustedRootExpired,
		dsse.CodeTrustedRootOlder, dsse.CodeIdentityNameOnly, dsse.CodeIdentityMismatch, dsse.CodeUnsupportedKey,
		dsse.CodeMalformedEnvelope, dsse.CodeJWSRefused)
	if want := commonEnum(t, "signatureRefusal"); !slices.Equal(got, want) {
		t.Errorf("refusal codes:\n got  %q\n want %q (common.json order)", got, want)
	}
}

// @obligation SEAM-go
func TestSchemesEqualCommonJSON(t *testing.T) {
	got := strs(dsse.SchemeECDSAP256SHA256, dsse.SchemeRSAPKCS1v15SHA256, dsse.SchemeRSAPSSSHA256)
	if want := commonEnum(t, "signatureScheme"); !slices.Equal(got, want) {
		t.Errorf("schemes:\n got  %q\n want %q (common.json order)", got, want)
	}
}

// @obligation SEAM-go
func TestEnvelopeJSONMatchesCommonJSON(t *testing.T) {
	env := dsse.Envelope{
		PayloadType: string(dsse.PayloadTypeC9DesiredState),
		Payload:     "eyJlbnZpcm9ubWVudCI6InByb2R1Y3Rpb24ifQ==",
		Signatures:  []dsse.Signature{{KeyID: "baori-release-2026", Sig: "c2ln"}},
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("encoding the envelope: %v", err)
	}
	docs := readCommon(t)
	envelope, err := schema.Compile("https://baori.ai/schema/common/v1.json#/$defs/dsseEnvelope", docs)
	if err != nil {
		t.Fatalf("compiling $defs.dsseEnvelope with its x-open enums: %v", err)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("decoding the envelope: %v", err)
	}
	if problems := envelope.Validate(value); len(problems) != 0 {
		t.Errorf("the Go envelope %s does not fit $defs.dsseEnvelope: %v", raw, problems)
	}
}

func TestRefusalIsAnErrorThatCarriesItsCode(t *testing.T) {
	var err error = &dsse.Refusal{Code: dsse.CodeWrongKey, Sentence: "Add the signing key to the trusted keys."}
	var refusal *dsse.Refusal
	if !errors.As(err, &refusal) || refusal.Code != dsse.CodeWrongKey {
		t.Fatalf("got %v, want a *Refusal with code wrong-key", err)
	}
	if err.Error() != "Add the signing key to the trusted keys." {
		t.Errorf("got %q, want the sentence", err.Error())
	}
}

// goImports maps each Go file under the runtime module to the packages it imports.
func goImports(t *testing.T) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	err := filepath.WalkDir(runtimeRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return skipHidden(path, d)
		}
		if strings.HasSuffix(path, ".go") {
			return addImports(out, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("reading the runtime imports: %v", err)
	}
	return out
}

func skipHidden(path string, d fs.DirEntry) error {
	if path != runtimeRoot && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
		return filepath.SkipDir
	}
	return nil
}

func addImports(out map[string][]string, path string) error {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(runtimeRoot, path)
	if err != nil {
		return err
	}
	rel = filepath.ToSlash(rel)
	for _, spec := range file.Imports {
		name, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return err
		}
		out[rel] = append(out[rel], name)
	}
	return nil
}

func under(name, module string) bool {
	return name == module || strings.HasPrefix(name, module+"/")
}

// @obligation AC-36
func TestImportBoundaries(t *testing.T) {
	for file, imports := range goImports(t) {
		inKeyless := strings.HasPrefix(file, "internal/dsse/keyless/")
		inDSSE := filepath.ToSlash(filepath.Dir(file)) == "internal/dsse"
		for _, name := range imports {
			if under(name, sigstoreGo) && !inKeyless {
				t.Errorf("%s imports %s; only runtime/internal/dsse/keyless may import sigstore-go", file, name)
			}
			if inDSSE && under(name, signingPkg) {
				t.Errorf("%s imports %s; runtime/internal/dsse must not import runtime/internal/signing", file, name)
			}
		}
	}
}

// @obligation AC-36
func TestGoModRequiresOnlyTheAllowedModules(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(runtimeRoot, "go.mod"))
	if err != nil {
		t.Fatalf("reading go.mod: %v", err)
	}
	allowed := []string{
		"github.com/go-sql-driver/mysql", "github.com/jackc/pgx/v5", "github.com/santhosh-tekuri/jsonschema/v6",
		sigstoreGo, "modernc.org/sqlite",
	}
	direct := directRequires(string(data))
	slices.Sort(direct)
	if !slices.Equal(direct, allowed) {
		t.Errorf("go.mod requires %q directly, want exactly %q (RL-cc7d)", direct, allowed)
	}
}

// directRequires lists the modules go.mod requires without an indirect mark.
func directRequires(goMod string) []string {
	var direct []string
	inBlock := false
	for line := range strings.Lines(goMod) {
		line = strings.TrimSpace(line)
		switch {
		case line == "require (":
			inBlock = true
		case inBlock && line == ")":
			inBlock = false
		case line == "" || strings.Contains(line, "// indirect"):
		case inBlock:
			direct = append(direct, strings.Fields(line)[0])
		case strings.HasPrefix(line, "require "):
			direct = append(direct, strings.Fields(line)[1])
		}
	}
	return direct
}

func TestSchemeOfAlgorithmMapsTrustPolicyLabels(t *testing.T) {
	for label, want := range map[string]dsse.Scheme{
		"ecdsa-p256-sha256":     dsse.SchemeECDSAP256SHA256,
		"rsa-2048-pss-sha256":   dsse.SchemeRSAPSSSHA256,
		"rsa-2048-pkcs1-sha256": dsse.SchemeRSAPKCS1v15SHA256,
	} {
		if got, ok := dsse.SchemeOfAlgorithm(label); !ok || got != want {
			t.Errorf("%s: got %q %v, want %q", label, got, ok, want)
		}
	}
	if _, ok := dsse.SchemeOfAlgorithm("rsa-pkcs1v15-sha256"); ok {
		t.Error("a scheme name is not a trust-policy label")
	}
}
