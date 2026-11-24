package imagesig_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// newBundle is a cosign 3 sign-blob bundle around the base64 signature, carrying the given key in its verification
// material, as cosign writes it.
func newBundle(t *testing.T, signature, embedded string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"mediaType": "application/vnd.dev.sigstore.bundle.v0.3+json",
		"verificationMaterial": map[string]any{
			"publicKey": map[string]string{"hint": embedded}, "tlogEntries": []any{},
		},
		"messageSignature": map[string]any{
			"messageDigest": map[string]string{"algorithm": "SHA2_256", "digest": "ignored"},
			"signature":     signature,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// oldBundle is the older cosign bundle form, its signature in base64Signature.
func oldBundle(t *testing.T, signature string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"base64Signature": signature, "cert": "", "rekorBundle": nil})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// @obligation AC-32 AC-35
// Covers AC-32
// Covers AC-35
func TestAC32AC35TheBundleAndThePlainBase64SignatureBothVerifyAndOnlyAKeyMismatchIsAWrongKey(t *testing.T) {
	f := load(t)
	signature := strings.TrimSpace(string(f.signature))
	tampered := bytes.Replace(f.payload, []byte(imagesig.SimpleSigningType), []byte("something else"), 1)
	cases := []struct {
		name      string
		key       bool
		payload   []byte
		signature []byte
		want      error
	}{
		{"a cosign 3 bundle", true, f.payload, newBundle(t, signature, ""), nil},
		{"an older bundle", true, f.payload, oldBundle(t, signature), nil},
		{"a plain base64 signature made before the bundle", true, f.payload, f.signature, nil},
		{"a tampered payload", true, tampered, newBundle(t, signature, ""), imagesig.ErrTampered},
		{"a bundle with no signature", true, f.payload, []byte(`{"messageSignature":{}}`), imagesig.ErrSignatureUnreadable},
		{"a bundle whose signature is not base64", true, f.payload, newBundle(t, "%%%", ""), imagesig.ErrSignatureUnreadable},
		{"JSON that is no bundle", true, f.payload, []byte(`{"signature":1}`), imagesig.ErrSignatureUnreadable},
		{"a real key mismatch", false, f.payload, newBundle(t, signature, ""), imagesig.ErrWrongKey},
	}
	for _, c := range cases {
		key := f.key
		if !c.key {
			key = f.other
		}
		err := imagesig.CheckImage(key, signedRepository, f.digest, c.payload, c.signature)
		if !errors.Is(err, c.want) || (c.want == nil) != (err == nil) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
		if c.want != nil && !errors.Is(c.want, imagesig.ErrWrongKey) && errors.Is(err, imagesig.ErrWrongKey) {
			t.Errorf("%s was reported as a wrong key", c.name)
		}
	}
}

// @obligation AC-34
// Covers AC-34
func TestAC34NoFailureCarriesKeyMaterialOrSignatureBytes(t *testing.T) {
	f := load(t)
	signature := strings.TrimSpace(string(f.signature))
	tampered := bytes.Replace(f.payload, []byte(imagesig.SimpleSigningType), []byte("something else"), 1)
	failures := []error{
		imagesig.CheckImage(f.other, signedRepository, f.digest, f.payload, newBundle(t, signature, "")),
		imagesig.CheckImage(f.key, signedRepository, f.digest, tampered, oldBundle(t, signature)),
		imagesig.CheckImage(f.key, signedRepository, f.digest, f.payload, []byte(`{"messageSignature":{"signature":"`+
			signature[:20]+`%"}}`)),
	}
	for _, err := range failures {
		if err == nil || strings.Contains(err.Error(), signature[:16]) || strings.Contains(err.Error(), "PUBLIC KEY") {
			t.Fatalf("the failure %v carries signature or key material", err)
		}
	}
}

// @obligation AC-36
// Covers AC-36
func TestAC36AKeyEmbeddedInTheBundleIsIgnoredAndTheCheckFailsAsAKeyMismatch(t *testing.T) {
	f := load(t)
	embedded := string(read(t, "cosign.pub"))
	err := imagesig.CheckImage(f.other, signedRepository, f.digest, f.payload,
		newBundle(t, strings.TrimSpace(string(f.signature)), embedded))
	if !errors.Is(err, imagesig.ErrWrongKey) {
		t.Fatalf("a bundle signed by the cosign key and carrying its key, pinned to another key, gave %v", err)
	}
}
