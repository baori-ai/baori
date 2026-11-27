package road

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// roots is an in-memory Roots: the root in force and the bytes installed.
type roots struct {
	current   *keyless.TrustedRoot
	installed []byte
	fail      bool
}

func (r *roots) CurrentRoot() *keyless.TrustedRoot { return r.current }

func (r *roots) InstallRoot(raw []byte) error {
	if r.fail {
		return errors.New("disk")
	}
	r.installed = raw
	root, err := keyless.LoadTrustedRoot(raw)
	r.current = root
	return err
}

// shippedWith is the shipped root with another serial and expiry, and optionally one authority's root replaced.
func shippedWith(t *testing.T, serial int, expires string, foreign bool) []byte {
	t.Helper()
	shipped, err := keyless.Shipped()
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(shipped.Bytes(), &file); err != nil {
		t.Fatal(err)
	}
	file["serial"], file["expires_at"] = serial, expires
	if foreign {
		sigstore := file["sigstore_trusted_root"].(map[string]any)
		authority := sigstore["certificateAuthorities"].([]any)[0].(map[string]any)
		certs := authority["certChain"].(map[string]any)["certificates"].([]any)
		certs[len(certs)-1] = map[string]any{"rawBytes": foreignCA(t)}
	}
	raw, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// foreignCA is a self-signed CA certificate Sigstore never vouched for, as standard base64 DER.
func foreignCA(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "not sigstore"}, IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, NotBefore: now.Add(-time.Hour),
		NotAfter: now.Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

func putRoot(t *testing.T, h http.Handler, raw []byte) sent {
	t.Helper()
	return send(t, h, http.MethodPut, "/_baori/v1/trusted-roots/"+chain.DigestOf(raw), rootType, raw)
}

// @obligation UE-13
// AC-17: a trusted root with a lower or equal serial, past its expiry or not chained to Sigstore's own root is refused
// with its named code; an accepted one is installed and in force for the next keyless check, and sending it again
// changes nothing.
func TestUE13ATrustedRootIsCheckedBeforeItIsInForce(t *testing.T) {
	shipped, err := keyless.Shipped()
	if err != nil {
		t.Fatal(err)
	}
	held := &roots{current: shipped}
	h := NewTrustedRootHandler(RootOptions{Policies: policies{digest: policyDigest}, Roots: held, Now: clockNow})
	putRoot(t, h, shippedWith(t, 1, "2027-12-25T00:00:00Z", false)).is(t, http.StatusConflict,
		chain.CodeRootLowerSerial)
	putRoot(t, h, shippedWith(t, 2, "2026-11-30T00:00:00Z", false)).is(t, http.StatusConflict, chain.CodeRootExpired)
	putRoot(t, h, shippedWith(t, 2, "2027-12-25T00:00:00Z", true)).is(t, http.StatusConflict,
		chain.CodeRootNotChained)
	if held.installed != nil {
		t.Fatal("a refused root was installed")
	}
	next := shippedWith(t, 2, "2027-12-25T00:00:00Z", false)
	got := putRoot(t, h, next)
	got.is(t, http.StatusCreated, "")
	if got.header.Get(PolicyDigestHeader) != policyDigest || held.current.Serial() != 2 {
		t.Fatalf("got serial %d, want the accepted root in force", held.current.Serial())
	}
	putRoot(t, h, next).is(t, http.StatusOK, "")
	verifier := Keyless(held, func() time.Time { return now })(keyless.Identity{})
	if verifier == nil {
		t.Fatal("no keyless verifier over the root in force")
	}
}

// @obligation UE-13
// The path digest, the media type and the root's bytes are checked before anything else; a root that cannot be kept
// is state-not-writable.
func TestUE13ABadRootUploadIsRefused(t *testing.T) {
	held := &roots{}
	h := NewTrustedRootHandler(RootOptions{Roots: held, Now: clockNow})
	next := shippedWith(t, 2, "2027-12-25T00:00:00Z", false)
	send(t, h, http.MethodPut, "/_baori/v1/trusted-roots/sha256:00", rootType, next).is(t, http.StatusBadRequest,
		chain.CodeDigestMismatch)
	send(t, h, http.MethodPut, "/_baori/v1/trusted-roots/"+chain.DigestOf(next), "application/json", next).is(t,
		http.StatusBadRequest, chain.CodeWrongMediaType)
	send(t, h, http.MethodPut, "/_baori/v1/trusted-roots/"+chain.DigestOf([]byte("x")), rootType, next).is(t,
		http.StatusBadRequest, chain.CodeDigestMismatch)
	putRoot(t, h, []byte(`{"serial":2}`)).is(t, http.StatusBadRequest, chain.CodeBadBundle)
	held.fail = true
	putRoot(t, h, next).is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
	if chained([]byte("x"), next) || chained(next, []byte(`{"sigstore_trusted_root":{"certificateAuthorities":[{}]}}`)) {
		t.Fatal("a root with no authorities was chained")
	}
}
