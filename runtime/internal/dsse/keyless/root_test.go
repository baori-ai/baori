package keyless_test

import (
	"crypto"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
)

// shippedRootSHA256 is the sha256 of packages/contract/trust/sigstore-trusted-root.json; a new root changes it here.
const shippedRootSHA256 = "4eecb5f1875b692c9ec0fbc8d4a62d06a39200dd9adc699c89362a1107bab895"

const contractRoot = "../../../../packages/contract/trust/sigstore-trusted-root.json"

// @obligation AC-26
func TestRootExpiryBoundary(t *testing.T) {
	root := loadRoot(t, "roots/current.json")
	expires := root.ExpiresAt()
	if root.Expired(expires) || !root.Expired(expires.Add(time.Second)) {
		t.Errorf("AC-26: the root must hold at exactly expires_at and lapse one second after")
	}
	bundle := readKitFile(t, provenance)
	if _, code := verifyAt(t, root, pinned(), expires, bundle); code != "" {
		t.Errorf("AC-26 at expires_at: got %q, want verified", code)
	}
	_, code := verifyAt(t, root, pinned(), expires.Add(time.Second), bundle)
	if code != string(dsse.CodeTrustedRootExpired) {
		t.Errorf("AC-26 one second after: got %q, want trusted-root-expired", code)
	}
	runKitCases(t, "keyless-root-at-expiry", "keyless-root-expired")
}

// rootFile rewrites the kit's current root with another serial and expiry.
func rootFile(t *testing.T, serial int, expires string) []byte {
	t.Helper()
	var file map[string]any
	if err := json.Unmarshal(readKitFile(t, "roots/current.json"), &file); err != nil {
		t.Fatalf("reading the kit root: %v", err)
	}
	file["serial"], file["expires_at"] = serial, expires
	out, err := json.Marshal(file)
	if err != nil {
		t.Fatalf("writing a root: %v", err)
	}
	return out
}

// offer signs a trusted-root document carrying the root file with a kit test key.
func offer(t *testing.T, keyName string, file []byte) []byte {
	t.Helper()
	signer, err := dsse.NewSigner(keyName, dsse.SchemeECDSAP256SHA256, kitPrivate(t, keyName))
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
	return raw
}

func kitPrivate(t *testing.T, name string) crypto.Signer {
	t.Helper()
	var keys struct {
		PKCS8 map[string]string `json:"pkcs8"`
	}
	if err := json.Unmarshal(readKitFile(t, "test-keys.json"), &keys); err != nil {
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

// @obligation AC-27
func TestRootOnlyMovesForward(t *testing.T) {
	current := loadRoot(t, "roots/current.json")
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	refused := map[string]struct {
		raw  []byte
		want dsse.Code
	}{
		"equal serial":   {offer(t, "root-signer", rootFile(t, 2, "2028-11-25T00:00:00Z")), dsse.CodeTrustedRootOlder},
		"lower serial":   {offer(t, "root-signer", rootFile(t, 1, "2028-11-25T00:00:00Z")), dsse.CodeTrustedRootOlder},
		"past expiry":    {offer(t, "root-signer", rootFile(t, 3, "2026-11-01T00:00:00Z")), dsse.CodeTrustedRootExpired},
		"expiry at now":  {offer(t, "root-signer", rootFile(t, 3, "2026-11-25T12:00:00Z")), dsse.CodeTrustedRootExpired},
		"not under root": {offer(t, "root-outside", rootFile(t, 3, "2028-11-25T00:00:00Z")), dsse.CodeTrustedRootOlder},
		"unreadable":     {offer(t, "root-signer", []byte("{}")), dsse.CodeTrustedRootOlder},
		"not envelope":   {[]byte("not json"), dsse.CodeMalformedEnvelope},
	}
	for name, c := range refused {
		next, err := current.Refresh(c.raw, now)
		if code := codeOf(t, err); code != string(c.want) || next != nil {
			t.Errorf("AC-27 %s: got %q, want %q and no root", name, code, c.want)
		}
		if current.Serial() != 2 {
			t.Fatalf("AC-27 %s: the root in force moved to serial %d", name, current.Serial())
		}
	}
	acceptedRootStaysInForce(t, current, now)
	runKitCases(t, "refresh-higher-serial", "refresh-equal-serial", "refresh-lower-serial", "refresh-past-expiry",
		"refresh-not-under-root")
}

// acceptedRootStaysInForce accepts a higher serial, reloads it from its persisted bytes and checks the shipped root
// never takes its place.
func acceptedRootStaysInForce(t *testing.T, current *keyless.TrustedRoot, now time.Time) {
	t.Helper()
	next, err := current.Refresh(offer(t, "root-signer", rootFile(t, 3, "2028-11-25T00:00:00Z")), now)
	if err != nil || next.Serial() != 3 {
		t.Fatalf("AC-27 higher serial: got %v, want serial 3 accepted", err)
	}
	persisted, err := keyless.LoadTrustedRoot(next.Bytes())
	if err != nil || persisted.Digest() != next.Digest() {
		t.Fatalf("AC-27: the accepted root does not reload from its persisted bytes: %v", err)
	}
	shipped, err := keyless.Shipped()
	if err != nil {
		t.Fatalf("loading the shipped root: %v", err)
	}
	if keyless.InForce(shipped, persisted) != persisted || keyless.InForce(persisted, shipped) != persisted {
		t.Errorf("AC-27: a persisted serial 3 must stay in force over the shipped serial %d", shipped.Serial())
	}
	if keyless.InForce(shipped, nil) != shipped || keyless.InForce(nil, persisted) != persisted {
		t.Errorf("AC-27: with one root, that root is in force")
	}
}

// @obligation AC-37
func TestShippedRootIsTheCopy(t *testing.T) {
	shipped, err := keyless.Shipped()
	if err != nil {
		t.Fatalf("AC-37 loading the shipped root: %v", err)
	}
	contract, err := os.ReadFile(contractRoot)
	if err != nil {
		t.Fatalf("AC-37 reading the contract trusted root: %v", err)
	}
	sum := sha256.Sum256(contract)
	if got := hex.EncodeToString(sum[:]); got != shippedRootSHA256 {
		t.Errorf("AC-37: the contract trusted root is sha256 %s, the test records %s", got, shippedRootSHA256)
	}
	if shipped.Digest() != "sha256:"+shippedRootSHA256 {
		t.Errorf("AC-37: the Go trusted root is %s, not a byte copy of the contract root", shipped.Digest())
	}
	expires := shipped.ExpiresAt()
	if shipped.DueForRenewal(expires.Add(-91*24*time.Hour)) || !shipped.DueForRenewal(expires.Add(-89*24*time.Hour)) {
		t.Errorf("AC-37: a root is due for renewal exactly within 90 days of its expiry")
	}
	if shipped.DueForRenewal(time.Now()) {
		t.Errorf("AC-37: the shipped trusted root expires on %s, within 90 days; ship a newer root",
			expires.Format(time.DateOnly))
	}
}

// @obligation AC-37
func TestSigstoreGoIsAnExactPin(t *testing.T) {
	data, err := os.ReadFile("../../../go.mod")
	if err != nil {
		t.Fatalf("AC-37 reading go.mod: %v", err)
	}
	pin := regexp.MustCompile(`(?m)^\s*github\.com/sigstore/sigstore-go v[0-9]+\.[0-9]+\.[0-9]+\s*$`)
	if !pin.Match(data) {
		t.Errorf("AC-37: go.mod must require sigstore-go at one exact release version")
	}
	if strings.Contains(string(data), "replace github.com/sigstore/sigstore-go") {
		t.Errorf("AC-37: go.mod must not replace sigstore-go")
	}
}

func TestLoadTrustedRootFailsClosed(t *testing.T) {
	for name, raw := range map[string]string{
		"not JSON":       "not json",
		"no serial":      `{"expires_at":"2027-01-01T00:00:00Z","signers":[],"sigstore_trusted_root":{}}`,
		"serial zero":    `{"serial":0,"expires_at":"2027-01-01T00:00:00Z","signers":[],"sigstore_trusted_root":{}}`,
		"local time":     `{"serial":1,"expires_at":"2027-01-01T00:00:00+01:00","signers":[]}`,
		"no sigstore":    `{"serial":1,"expires_at":"2027-01-01T00:00:00Z","signers":[]}`,
		"no expires_at":  `{"serial":1,"signers":[],"sigstore_trusted_root":{}}`,
		"invalid UTF-8":  "\xff",
		"wrong sigstore": `{"serial":1,"expires_at":"2027-01-01T00:00:00Z","signers":[],"sigstore_trusted_root":[]}`,
	} {
		if _, err := keyless.LoadTrustedRoot([]byte(raw)); codeOf(t, err) != string(dsse.CodeTrustedRootExpired) {
			t.Errorf("%s: got %v, want trusted-root-expired", name, err)
		}
	}
}
