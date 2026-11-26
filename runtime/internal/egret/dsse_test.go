package egret

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
)

func c9Types() []dsse.PayloadType {
	return []dsse.PayloadType{
		dsse.PayloadTypeC9DesiredState, dsse.PayloadTypeC9PermissionSnapshot, dsse.PayloadTypeC9EgretStatement,
		dsse.PayloadTypeC9SyncCall, dsse.PayloadTypeC9ObservedState, dsse.PayloadTypeC9KeyRotation,
		dsse.PayloadTypeC9TrustedRoot, dsse.PayloadTypeC9IdentityStatement, dsse.PayloadTypeC9Confirmation,
	}
}

// @obligation AC-42
// AC-42: a valid compact JWS offered as each C9 document is refused with jws-refused and no other verification path
// runs: the document verifier, a key rotation, Egret's side of the sync call and a trusted-root refresh all refuse it,
// and no setting re-enables JWS.
func TestJWSIsRefusedForEveryDocument(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(1_800_000_000, 0)
	pinned := pinnedOf(root, doc, kidEgret1)
	jws := compactJWS()
	for _, pt := range c9Types() {
		if _, err := VerifyDocument(pinned, pt, jws, now, nil); codeOf(err) != string(dsse.CodeJWSRefused) {
			t.Errorf("%s: got %v, want jws-refused", pt, err)
		}
	}
	if _, _, err := pinned.Rotate(jws, now, 0); codeOf(err) != string(dsse.CodeJWSRefused) {
		t.Errorf("key rotation: got %v, want jws-refused", err)
	}
	server, _ := ServerKey(newKey(t).Public())
	if _, _, err := VerifySyncCall(server, []byte(jws), "e", Ledger{}, now); codeOf(err) !=
		string(dsse.CodeJWSRefused) {
		t.Errorf("sync call: got %v, want jws-refused", err)
	}
	shipped, err := keyless.Shipped()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := shipped.Refresh([]byte(jws), now); err == nil || !strings.Contains(err.Error(), "JWS") {
		t.Errorf("trusted root: got %v, want the jws-refused sentence", err)
	}
	if strings.Contains(strings.ToLower(Refusal{Code: string(dsse.CodeJWSRefused)}.Sentence()), "setting") {
		t.Error("the jws-refused sentence names a setting that re-enables JWS")
	}
}

// @obligation AC-43
// AC-43: the egret packages verify C9 documents only through dsse.Verifier: no source file imports the JWT package,
// calls a JWT verifier, or decodes base64url parts of a compact JWS, and the document verifier calls Verify before
// anything reads the payload.
func TestOnlyDSSEVerifiesC9(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		return checkNoJWS(t, path)
	})
	if err != nil {
		t.Fatal(err)
	}
	order := callOrder(t, "verify.go", "verifyShape")
	verify, read := strings.Index(order, "Verify,"), strings.Index(order, "Unmarshal,")
	if verify < 0 || read < 0 || verify > read {
		t.Fatalf("the document verifier reads the payload before Verify returns: %s", order)
	}
}

// checkNoJWS fails when a source file imports the JWT package, calls a JWT verifier or decodes base64url parts.
func checkNoJWS(t *testing.T, path string) error {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	checkNoJWTImport(t, path, file)
	ast.Inspect(file, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if name := selector.Sel.Name; name == "VerifyJWT" || name == "RawURLEncoding" && decodes(file, selector) &&
			!webAuthn(path) {
			t.Errorf("%s reads a JWS through %s", path, name)
		}
		return true
	})
	ast.Inspect(file, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && splitsSegments(call) {
			t.Errorf("%s splits a compact JWS into its segments", path)
		}
		return true
	})
	return nil
}

// checkNoJWTImport fails when a parsed source file imports the JWT package.
func checkNoJWTImport(t *testing.T, path string, file *ast.File) {
	t.Helper()
	for _, spec := range file.Imports {
		if imported, _ := strconv.Unquote(spec.Path.Value); strings.HasSuffix(imported, "/internal/signing") {
			t.Errorf("%s imports the JWT package", path)
		}
	}
}

// webAuthn says whether a file reads WebAuthn fields, which are base64url by the WebAuthn standard and carry no JWS:
// the server passkey and the viewing link page.
func webAuthn(path string) bool {
	return strings.HasPrefix(path, "passkey/") || strings.HasPrefix(path, "viewlink/")
}

// splitsSegments says whether a call cuts a string at "." the way a compact JWS is cut into its three segments.
func splitsSegments(call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || !slices.Contains([]string{"Split", "SplitN", "SplitAfter", "Cut", "Count"}, selector.Sel.Name) {
		return false
	}
	for _, arg := range call.Args {
		if literal, ok := arg.(*ast.BasicLit); ok && literal.Value == `"."` {
			return true
		}
	}
	return false
}

// decodes says whether a base64url selector is used to decode, anywhere in the file.
func decodes(file *ast.File, selector *ast.SelectorExpr) bool {
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		if call, ok := node.(*ast.SelectorExpr); ok && call.X == selector && strings.HasPrefix(call.Sel.Name, "Decode") {
			found = true
		}
		return true
	})
	return found
}

// callOrder lists the selector calls of one function in source order.
func callOrder(t *testing.T, path, function string) string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var order strings.Builder
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != function {
			continue
		}
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok {
				if selector, ok := call.Fun.(*ast.SelectorExpr); ok {
					order.WriteString(selector.Sel.Name + ",")
				}
			}
			return true
		})
	}
	return order.String()
}

// @obligation AC-44
// AC-44: an envelope of one C9 document type offered where another is expected is refused with wrong-payload-type, for
// every pair of C9 types.
func TestPayloadTypesAreNotInterchangeable(t *testing.T) {
	doc := newKey(t)
	now := time.Unix(1_800_000_000, 0)
	pinned := pinnedOf(newKey(t), doc, kidEgret1)
	for _, signed := range c9Types() {
		raw := signEnv(t, doc, kidEgret1, signed, docClaims{Freshness: NewFreshness(now, time.Minute, 1)})
		for _, want := range c9Types() {
			_, err := VerifyDocument(pinned, want, raw, now, nil)
			switch {
			case signed == want && err != nil:
				t.Errorf("%s as itself: got %v, want accepted", signed, err)
			case signed != want && codeOf(err) != string(dsse.CodeWrongPayloadType):
				t.Errorf("%s as %s: got %v, want wrong-payload-type", signed, want, err)
			}
		}
	}
}
