package apply

import (
	"crypto"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

const signingKit = "../../../../packages/contract/conformance/signing"

func kitFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(signingKit, filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("reading kit file %s: %v", name, err)
	}
	return data
}

func kitSigner(t *testing.T, name string) crypto.Signer {
	t.Helper()
	var keys struct {
		PKCS8 map[string]string `json:"pkcs8"`
	}
	if err := json.Unmarshal(kitFile(t, "test-keys.json"), &keys); err != nil {
		t.Fatalf("reading the kit test keys: %v", err)
	}
	der, _ := base64.StdEncoding.DecodeString(keys.PKCS8[name])
	key, err := x509.ParsePKCS8PrivateKey(der)
	signer, ok := key.(crypto.Signer)
	if err != nil || !ok {
		t.Fatalf("reading kit test key %q: %v", name, err)
	}
	return signer
}

func rootWith(t *testing.T, serial int, expires string) []byte {
	t.Helper()
	var file map[string]any
	if err := json.Unmarshal(kitFile(t, "roots/current.json"), &file); err != nil {
		t.Fatalf("reading the kit root: %v", err)
	}
	file["serial"], file["expires_at"] = serial, expires
	out, err := json.Marshal(file)
	if err != nil {
		t.Fatalf("writing a root: %v", err)
	}
	return out
}

func rootOffer(t *testing.T, file []byte) string {
	t.Helper()
	signer, err := dsse.NewSigner("root-signer", dsse.SchemeECDSAP256SHA256, kitSigner(t, "root-signer"))
	if err != nil {
		t.Fatalf("building the signer: %v", err)
	}
	doc, err := json.Marshal(map[string]any{"sequence": 3, "trusted_root": base64.StdEncoding.EncodeToString(file)})
	if err != nil {
		t.Fatalf("writing the document: %v", err)
	}
	raw, err := signer.Sign(dsse.PayloadTypeC9TrustedRoot, doc)
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	return string(raw)
}

func loadedRoot(t *testing.T, raw []byte) *TrustedRoot {
	t.Helper()
	root, err := keyless.LoadTrustedRoot(raw)
	if err != nil {
		t.Fatalf("loading a root: %v", err)
	}
	return root
}

type rootCase struct {
	name  string
	saved []byte
	ref   egret.RootRef
	offer string
	want  string
}

func rootCases(t *testing.T) []rootCase {
	t.Helper()
	next := rootWith(t, 3, "2028-11-25T00:00:00Z")
	ref := egret.RootRef{Serial: 3, ExpiresAt: "2028-11-25T00:00:00Z", Digest: loadedRoot(t, next).Digest()}
	wrong := ref
	wrong.Digest = "sha256:0000"
	return []rootCase{
		{name: "a reference no newer needs nothing", ref: egret.RootRef{Serial: 2}, want: CodeApplied},
		{name: "accepted", ref: ref, offer: rootOffer(t, next), want: CodeApplied},
		{name: "no offer", ref: ref, want: string(dsse.CodeTrustedRootOlder)},
		{name: "not an envelope", ref: ref, offer: "not json", want: string(dsse.CodeMalformedEnvelope)},
		{name: "another digest", ref: wrong, offer: rootOffer(t, next), want: string(dsse.CodeTrustedRootOlder)},
		{name: "a saved root that does not read", saved: []byte("x"), ref: ref, want: egret.ErrRootUnreadable.Code},
	}
}

func TestATrustedRootRefreshIsTakenOnlyAsReferenced(t *testing.T) {
	current := loadedRoot(t, kitFile(t, "roots/current.json"))
	for _, c := range rootCases(t) {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.pipeline.Root = current
			if c.saved != nil {
				_ = f.store.MemoryStore.Save(egret.State{Trust: egret.Confirmed, TrustedRoot: c.saved})
			}
			doc := egret.DesiredState{
				Environment: env, ConfigVersion: "c1", Freshness: f.fresh(1), ContractVersion: egret.ContractVersion,
				TrustedRootRef: c.ref,
			}
			reply := egret.Reply{Desired: f.sign(f.doc, doc), TrustedRoot: c.offer}
			if got := f.apply(reply); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
			state, _ := f.store.Load()
			if c.name == "accepted" && f.pipeline.InForce(state).Serial() != 3 {
				t.Fatalf("the accepted root is not in force")
			}
			if c.saved != nil && f.pipeline.InForce(state) != nil {
				t.Fatalf("a saved root that does not read left a root in force")
			}
		})
	}
}

func TestTheShippedRootIsInForceWithNothingSaved(t *testing.T) {
	p := &Pipeline{}
	shipped, err := keyless.Shipped()
	if err != nil {
		t.Fatal(err)
	}
	if got := p.InForce(egret.State{}); got == nil || got.Serial() != shipped.Serial() {
		t.Fatalf("got %v, want the shipped root", got)
	}
	var refusal egret.Refusal
	if !errors.As(signatureOf(errors.New("other")), &refusal) || refusal.Code != string(dsse.CodeTrustedRootOlder) {
		t.Fatalf("an unnamed refresh error was not trusted-root-older")
	}
}
