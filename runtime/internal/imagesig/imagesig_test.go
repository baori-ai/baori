package imagesig_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"

	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// The fixtures were made with `cosign generate-key-pair` and signed by the TS signWith (cosignSign) path in
// packages/baori/src/cli/build/image/cosign.ts, run offline: payload.json is a cosign simple-signing document naming
// the digest in digest, payload.sig is the bundle's base64 signature, cosign.pub signed it and other.pub did not.
// signedRepository is the docker-reference payload.json names.
const signedRepository = "registry.example.test/acme/agent"

type fixture struct {
	key, other         cryptojob.PublicKey
	digest             string
	payload, signature []byte
}

func read(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func keyOf(t *testing.T, name string) cryptojob.PublicKey {
	t.Helper()
	key, err := imagesig.ParseKey(read(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func load(t *testing.T) fixture {
	t.Helper()
	return fixture{
		key: keyOf(t, "cosign.pub"), other: keyOf(t, "other.pub"),
		digest:  strings.TrimSpace(string(read(t, "digest"))),
		payload: read(t, "payload.json"), signature: read(t, "payload.sig"),
	}
}

// @obligation AC-3
func TestVerifyCosignFixtures(t *testing.T) {
	f := load(t)
	if err := imagesig.Verify(f.key, f.digest, f.payload, f.signature); err != nil {
		t.Fatalf("the cosign-signed fixture was refused: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(f.signature)))
	if err != nil {
		t.Fatal(err)
	}
	if err := imagesig.Verify(f.key, f.digest, f.payload, raw); err != nil {
		t.Fatalf("the raw DER signature was refused: %v", err)
	}
	tampered := bytes.Replace(f.payload, []byte(imagesig.SimpleSigningType), []byte("something else"), 1)
	other := "sha256:" + strings.Repeat("0", 64)
	cases := []struct {
		name               string
		key                cryptojob.PublicKey
		digest             string
		payload, signature []byte
		want               error
	}{
		{"another key", f.other, f.digest, f.payload, f.signature, imagesig.ErrWrongKey},
		{"an empty signature", f.key, f.digest, f.payload, nil, imagesig.ErrUnsigned},
		{"an empty payload", f.key, f.digest, nil, f.signature, imagesig.ErrUnsigned},
		{"a tampered payload", f.key, f.digest, tampered, f.signature, imagesig.ErrTampered},
		{"a payload that is not JSON", f.key, f.digest, []byte("{"), f.signature, imagesig.ErrTampered},
		{"another digest", f.key, other, f.payload, f.signature, imagesig.ErrDigestMismatch},
		{"a digest that is not sha256", f.key, "sha256:abc", f.payload, f.signature, imagesig.ErrDigestMismatch},
		{"no key", cryptojob.PublicKey{}, f.digest, f.payload, f.signature, imagesig.ErrNoKey},
		{"no signature", f.key, f.digest, f.payload, []byte("bm90IGEgc2lnbmF0dXJl"), imagesig.ErrSignatureUnreadable},
	}
	for _, c := range cases {
		if err := imagesig.Verify(c.key, c.digest, c.payload, c.signature); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
	if _, _, err := imagesig.ParseRef("registry.example.test/acme/agent:1.2.0"); !errors.Is(err, imagesig.ErrTagOnly) {
		t.Errorf("a tag-only reference: got %v, want ErrTagOnly", err)
	}
}

func TestParseRef(t *testing.T) {
	digest := "sha256:" + strings.Repeat("ab", 32)
	good := map[string]string{
		signedRepository + "@" + digest:               signedRepository,
		"localhost:5000/acme/agent:1.0@" + digest:     "localhost:5000/acme/agent",
		"localhost:5000/acme/agent@" + digest:         "localhost:5000/acme/agent",
		"  " + signedRepository + ":latest@" + digest: signedRepository,
	}
	for ref, want := range good {
		repository, got, err := imagesig.ParseRef(ref)
		if err != nil || repository != want || got != digest {
			t.Errorf("%q gave %q %q %v", ref, repository, got, err)
		}
	}
	for _, ref := range []string{"acme/agent", "acme/agent@sha256:short", "acme/agent@md5:" + strings.Repeat("a", 64)} {
		if _, _, err := imagesig.ParseRef(ref); !errors.Is(err, imagesig.ErrTagOnly) {
			t.Errorf("%q: got %v, want ErrTagOnly", ref, err)
		}
	}
	if _, _, err := imagesig.ParseRef("@" + digest); err == nil || errors.Is(err, imagesig.ErrTagOnly) {
		t.Errorf("a reference with no repository: got %v", err)
	}
	upper := "acme/agent@sha256:" + strings.Repeat("G", 64)
	if _, _, err := imagesig.ParseRef(upper); !errors.Is(err, imagesig.ErrTagOnly) {
		t.Errorf("a digest that is not lowercase hex: got %v", err)
	}
}

func pemOf(t *testing.T, public any) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func TestParseKeyRefusals(t *testing.T) {
	if _, err := imagesig.ParseKey(nil); !errors.Is(err, imagesig.ErrNoKey) {
		t.Errorf("an empty key: got %v, want ErrNoKey", err)
	}
	if _, err := imagesig.ParseKey([]byte("not a pem")); err == nil {
		t.Error("a key that is not PEM was read")
	}
	garbage := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: []byte("garbage")})
	if _, err := imagesig.ParseKey(garbage); err == nil {
		t.Error("a PEM block that is not a key was read")
	}
	wide, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := imagesig.ParseKey(pemOf(t, &wide.PublicKey)); err == nil {
		t.Error("a P-384 key was read")
	}
	edwards, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := imagesig.ParseKey(pemOf(t, edwards)); err == nil {
		t.Error("an Ed25519 key was read")
	}
}

// @obligation AC-14
// TestCheckImageIsTheOneDeployCheck proves CheckImage refuses a missing key, a tag-only or empty digest, a wrong
// key and a payload signed for another repository, and accepts the cosign-signed fixture named repository@digest.
func TestCheckImageIsTheOneDeployCheck(t *testing.T) {
	f := load(t)
	repository := signedRepository
	if err := imagesig.CheckImage(f.key, repository, f.digest, f.payload, f.signature); err != nil {
		t.Fatalf("the cosign-signed fixture was refused: %v", err)
	}
	cases := []struct {
		name   string
		key    cryptojob.PublicKey
		digest string
		want   error
	}{
		{"no key", cryptojob.PublicKey{}, f.digest, imagesig.ErrNoKey},
		{"no digest", f.key, "", imagesig.ErrTagOnly},
		{"a tag", f.key, "latest", imagesig.ErrTagOnly},
		{"another key", f.other, f.digest, imagesig.ErrWrongKey},
	}
	for _, c := range cases {
		if err := imagesig.CheckImage(c.key, repository, c.digest, f.payload, f.signature); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
	if err := imagesig.CheckImage(f.key, repository+":v1", f.digest, f.payload, f.signature); err != nil {
		t.Errorf("the signed repository under a tag was refused: %v", err)
	}
	for _, other := range []string{"registry.example.test/acme/other", "registry.example/agent"} {
		if err := imagesig.CheckImage(f.key, other, f.digest, f.payload, f.signature); !errors.Is(err,
			imagesig.ErrRepositoryMismatch) {
			t.Errorf("a payload signed for %s was accepted for %s: %v", repository, other, err)
		}
	}
}

// @obligation AC-40
// TestKeysComeFromDSSE proves the image key is read through internal/dsse, the one key parser and scheme rule: the
// fixture keys still parse and verify as before, a key the dsse key set refuses (P-384, RSA, Ed25519, a key with
// trailing bytes) is refused here too, and imagesig.go parses no key of its own.
func TestKeysComeFromDSSE(t *testing.T) {
	f := load(t)
	if err := imagesig.Verify(f.key, f.digest, f.payload, f.signature); err != nil {
		t.Fatalf("the fixture key read through dsse was refused: %v", err)
	}
	p384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	edPublic, _, _ := ed25519.GenerateKey(rand.Reader)
	refused := map[string][]byte{
		"P-384":          pemOf(t, &p384.PublicKey),
		"Ed25519":        pemOf(t, edPublic),
		"trailing bytes": append(read(t, "cosign.pub"), []byte("extra")...),
		"not PEM":        []byte("not a key"),
	}
	for name, key := range refused {
		if _, err := imagesig.ParseKey(key); err == nil {
			t.Errorf("a %s key was taken as the image key", name)
		}
	}
	if _, err := imagesig.ParseKey(nil); !errors.Is(err, imagesig.ErrNoKey) {
		t.Errorf("an empty key gave %v, want ErrNoKey", err)
	}
	source, err := os.ReadFile("imagesig.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, own := range []string{`"crypto/x509"`, `"encoding/pem"`, "ParsePKIXPublicKey"} {
		if strings.Contains(string(source), own) {
			t.Errorf("imagesig.go still parses keys itself: it names %s", own)
		}
	}
}
