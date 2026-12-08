package suite_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

const (
	shipped   = "../../../../packages/contract/crypto"
	suiteName = "crypto-suite.json"
	aesGCM    = "aes-256-gcm"
	swapDrill = "swap-drill"
	secretID  = cryptojob.KeyID("s1:abc")
)

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // fixed test paths
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}

func loaded(t *testing.T) *suite.Suite {
	t.Helper()
	s, err := suite.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

// @obligation AC-5
func TestAC5EmbeddedCopiesEqualTheShippedFiles(t *testing.T) {
	for _, name := range []string{suiteName, "vendor-schemes.json"} {
		if !bytes.Equal(read(t, name), read(t, filepath.Join(shipped, name))) {
			t.Errorf("the embedded %s differs from packages/contract/crypto; "+
				"run go generate in runtime/internal/cryptojob/suite", name)
		}
	}
}

// @obligation AC-5
func TestAC5LoadReturnsTheShippedSuite(t *testing.T) {
	s := loaded(t)
	fromDisk, err := suite.Parse(read(t, filepath.Join(shipped, suiteName)))
	if err != nil {
		t.Fatalf("Parse the shipped file: %v", err)
	}
	if fmt.Sprint(*s) != fmt.Sprint(*fromDisk) {
		t.Errorf("Load gave %+v, the shipped file says %+v", *s, *fromDisk)
	}
	want := map[suite.Job]string{
		suite.JobTransit: "x25519-mlkem768", suite.JobSignLongLived: "ecdsa-p256-sha256+ml-dsa-65",
		suite.JobSignRequest: "ecdsa-p256-sha256", suite.JobSeal: aesGCM, suite.JobMAC: "hmac-sha256",
		suite.JobKeyedDigest: "hmac-sha256", suite.JobKDF: "hkdf-sha256", suite.JobDigest: "sha256",
	}
	for _, j := range suite.Jobs() {
		if got := strings.Join(s.Algorithms(j), "+"); got != want[j] {
			t.Errorf("%s = %q, want %q", j, got, want[j])
		}
	}
	if again, _ := suite.Load(); again != s {
		t.Error("Load parsed the suite twice")
	}
}

// @obligation AC-5
func TestAC5LoadReturnsTheShippedSettings(t *testing.T) {
	s := loaded(t)
	if s.Version.String() != "2026.12" || s.Floor.String() != "2026.12" || s.Transit.MinTLS != "1.3" {
		t.Errorf("version, floor or minTls wrong: %+v", *s)
	}
	if s.Spare != nil {
		t.Error("the shipped suite has no spare")
	}
	if s.Rotation.ServerKey != 90*24*time.Hour || s.Rotation.MemoryKey != 365*24*time.Hour {
		t.Errorf("rotation = %+v", s.Rotation)
	}
	old := suite.Accepted{
		Job: suite.JobSeal, Algorithm: "aes-256-gcm-untagged", EndDate: time.Date(2027, 6, 30, 0, 0, 0, 0, time.UTC),
	}
	if len(s.StillAccepted) != 1 || s.StillAccepted[0] != old {
		t.Errorf("stillAccepted = %+v", s.StillAccepted)
	}
}

// @obligation AC-5
func TestAC5VendorReadsTheShippedList(t *testing.T) {
	schemes, err := suite.Vendor()
	if err != nil {
		t.Fatalf("Vendor: %v", err)
	}
	var fromDisk []suite.VendorScheme
	if err := json.Unmarshal(read(t, filepath.Join(shipped, "vendor-schemes.json")), &fromDisk); err != nil {
		t.Fatal(err)
	}
	if len(schemes) == 0 || fmt.Sprint(schemes) != fmt.Sprint(fromDisk) {
		t.Fatalf("Vendor gave %d entries, the shipped list has %d", len(schemes), len(fromDisk))
	}
	if schemes[0].Name != "stripe" || schemes[0].Reason == "" || len(schemes[0].Files) == 0 {
		t.Errorf("first entry = %+v", schemes[0])
	}
}

func TestVersionsCompareAsTwoIntegers(t *testing.T) {
	newer, _ := suite.ParseVersion("2027.1")
	older, _ := suite.ParseVersion("2026.12")
	if !older.Less(newer) || newer.Less(older) || newer.Less(newer) || newer.String() != "2027.1" {
		t.Errorf("2026.12 must be older than 2027.1")
	}
	for _, bad := range []string{"", "2026", "2026.13", "2026.0", "26.12", "2026.12.1"} {
		if _, err := suite.ParseVersion(bad); err == nil {
			t.Errorf("ParseVersion(%q) passed", bad)
		}
	}
}

func shippedWith(t *testing.T, change func(map[string]any)) []byte {
	t.Helper()
	var raw map[string]any
	if err := json.Unmarshal(read(t, suiteName), &raw); err != nil {
		t.Fatal(err)
	}
	change(raw)
	b, _ := json.Marshal(raw)
	return b
}

func set(path ...string) func(map[string]any) {
	return func(r map[string]any) {
		if len(path) == 3 {
			part, _ := r[path[0]].(map[string]any)
			part[path[1]] = path[2]
			return
		}
		r[path[0]] = path[1]
	}
}

func oldEntry(algorithm, endDate string) func(map[string]any) {
	return func(r map[string]any) {
		r["stillAccepted"] = []any{map[string]any{"job": "sealing", "algorithm": algorithm, "endDate": endDate}}
	}
}

func TestValidateRefusesEachBadSuiteInOneSentence(t *testing.T) {
	today := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		change func(map[string]any)
		now    time.Time
		want   string
	}{
		"missing job":       {set("mac", ""), today, "missing the mac job"},
		"unknown algorithm": {set("digest", "md5"), today, "md5 for digest, which has no driver"},
		"swap-drill":        {set("sealing", "cipher", swapDrill), today, "release builds carry no swap-drill driver"},
		"spare":             {set("spare", swapDrill), today, "release builds carry no swap-drill driver"},
		"old unknown":       {oldEntry("des", "2027-06-30"), today, "des for sealing"},
		"floor above suite": {set("floor", "2027.1"), today, "floor 2027.1 is above its version 2026.12"},
		"min tls":           {set("transit", "minTls", "1.2"), today, "minTls must be 1.3"},
	}
	for name, c := range cases {
		s, err := suite.Parse(shippedWith(t, c.change))
		if err != nil {
			t.Fatalf("%s: Parse: %v", name, err)
		}
		if err := s.Validate(c.now, suite.Production); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}

func TestAPastEndDateLoadsAndIsNoLongerAccepted(t *testing.T) {
	s, err := suite.Parse(shippedWith(t, oldEntry("aes-256-gcm-untagged", "2020-01-31")))
	if err != nil {
		t.Fatalf("a past end date must not stop the suite loading: %v", err)
	}
	after := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	if err := s.Validate(after, suite.Production); err != nil {
		t.Fatalf("a past end date must not fail Validate: %v", err)
	}
	if s.Accepts(suite.JobSeal, "aes-256-gcm-untagged", after) {
		t.Error("an expired entry must not be accepted")
	}
	err = s.CheckRead(suite.JobSeal, "aes-256-gcm-untagged", after)
	if err == nil || !strings.Contains(err.Error(), "sealing") || !strings.Contains(err.Error(), "2020-01-31") {
		t.Errorf("an expired read must name the job and end date: %v", err)
	}
	if s.CheckRead(suite.JobSeal, "aes-256-gcm", after) != nil {
		t.Error("the suite algorithm is never an expired read")
	}
}

func TestValidatePassesTheLastDayAndADrillBuild(t *testing.T) {
	s, _ := suite.Parse(read(t, suiteName))
	if err := s.Validate(time.Date(2027, 6, 30, 23, 59, 0, 0, time.UTC), suite.Production); err != nil {
		t.Errorf("the last day of the end date must pass: %v", err)
	}
	drill := func(name string) bool { return name == swapDrill || suite.Production(name) }
	swapped, _ := suite.Parse(shippedWith(t, set("sealing", "cipher", swapDrill)))
	if err := swapped.Validate(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC), drill); err != nil {
		t.Errorf("a drill build with a swap-drill driver must pass: %v", err)
	}
}

func TestParseRefusesABadShape(t *testing.T) {
	for name, b := range map[string][]byte{
		"not json":          []byte("{"),
		"unknown field":     shippedWith(t, set("extra", "1")),
		"bad version":       shippedWith(t, set("suite", "2026")),
		"bad floor":         shippedWith(t, set("floor", "x")),
		"bad end date":      shippedWith(t, oldEntry("aes-256-gcm-untagged", "soon")),
		"bad server period": shippedWith(t, set("rotation", "serverKey", "3m")),
		"bad memory period": shippedWith(t, set("rotation", "memoryKey", "0d")),
	} {
		if _, err := suite.Parse(b); err == nil {
			t.Errorf("%s: Parse passed", name)
		}
	}
}

func TestAcceptsTheSuiteAlgorithmAndInDateOldOnes(t *testing.T) {
	s, _ := suite.Parse(read(t, suiteName))
	inDate := time.Date(2027, 6, 30, 23, 0, 0, 0, time.UTC)
	switch {
	case !s.Accepts(suite.JobSignLongLived, "ml-dsa-65", inDate):
		t.Error("ml-dsa-65 must be accepted for signing.longLived")
	case !s.Accepts(suite.JobSeal, "aes-256-gcm-untagged", inDate):
		t.Error("the untagged cipher must be read until its end date")
	case s.Accepts(suite.JobSeal, "aes-256-gcm-untagged", inDate.Add(2*time.Hour)):
		t.Error("the untagged cipher must not be read after its end date")
	case s.Accepts(suite.JobSignRequest, "ml-dsa-65", inDate):
		t.Error("ml-dsa-65 is not the request algorithm")
	case s.Algorithms("nope") != nil:
		t.Error("an unknown job has no algorithms")
	}
}

// The cryptojob and keystore seams have no test file of their own in this workstream; these prove their frozen
// behaviour until jobs_test.go and keystore_test.go land.

func TestKeyIDsFollowTheFormula(t *testing.T) {
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	k := cryptojob.FromECDSA(ec, "g1")
	pub := k.Public()
	sum := sha256.Sum256(append([]byte("ecdsa-p256-sha256\x00"), pub.Bytes...))
	if want := cryptojob.KeyID("k1:" + hex.EncodeToString(sum[:16])); k.ID() != want || pub.ID != want {
		t.Errorf("key id %s, want %s", k.ID(), want)
	}
	if k.Algorithm() != cryptojob.AlgECDSAP256 || k.Generation() != "g1" {
		t.Errorf("algorithm or generation wrong: %s", k)
	}
	block := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub.Bytes})
	if parsed, err := cryptojob.ParsePublicPEM(block, "g1"); err != nil || parsed.ID != pub.ID {
		t.Errorf("ParsePublicPEM: %v", err)
	}
}

func printsMaterial(shown any) bool {
	text, _ := json.Marshal(shown)
	for _, out := range []string{fmt.Sprint(shown), fmt.Sprintf("%#v", shown), fmt.Sprintf("%+v", shown), string(text)} {
		if strings.Contains(out, "0123") || strings.Contains(out, "derived") || strings.Contains(out, "D:") {
			return true
		}
	}
	return false
}

func TestKeysPrintOnlyTheirIDAndAlgorithm(t *testing.T) {
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	k := cryptojob.FromECDSA(ec, "g1")
	secret, err := cryptojob.NewSecretKey(secretID, aesGCM, []byte("0123456789abcdef0123456789abcdef"))
	if err != nil || secret.ID() != secretID || secret.Algorithm() != aesGCM {
		t.Fatalf("NewSecretKey: %v", err)
	}
	raw := cryptojob.RawSecret([]byte("derived"))
	stored := keystore.Key{Entry: keystore.Entry{ID: secretID, Algorithm: aesGCM}}
	for _, shown := range []any{k, k.Public(), secret, raw, stored} {
		if printsMaterial(shown) {
			t.Errorf("a key printed material: %s", shown)
		}
	}
	if fmt.Sprint(secret) != "key s1:abc (aes-256-gcm)" || fmt.Sprint(raw) != "key raw (raw)" {
		t.Errorf("printed %s and %s", secret, raw)
	}
}

func TestParsePublicRefusesWrongKeys(t *testing.T) {
	junk := []byte("not a key")
	for name, err := range map[string]error{
		"pem":     func() error { _, err := cryptojob.ParsePublicPEM([]byte("x"), "g1"); return err }(),
		"ecdsa":   func() error { _, err := cryptojob.ParsePublic(cryptojob.AlgECDSAP256, junk, "g1"); return err }(),
		"ml-dsa":  func() error { _, err := cryptojob.ParsePublic(cryptojob.AlgMLDSA65, junk, "g1"); return err }(),
		"unknown": func() error { _, err := cryptojob.ParsePublic("rsa", junk, "g1"); return err }(),
		"long id": func() error {
			_, err := cryptojob.NewSecretKey(cryptojob.KeyID(strings.Repeat("a", 33)), "x", nil)
			return err
		}(),
	} {
		var refusal *cryptojob.Refusal
		if !errors.As(err, &refusal) {
			t.Errorf("%s: got %v, want a Refusal", name, err)
		}
	}
	p384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&p384.PublicKey)
	if _, err := cryptojob.ParsePublic(cryptojob.AlgECDSAP256, der, "g1"); !errors.Is(err, cryptojob.ErrWrongKey) {
		t.Errorf("a P-384 key must be refused: %v", err)
	}
	k, err := cryptojob.ParsePublic(cryptojob.AlgMLDSA65, make([]byte, 1952), "g2")
	if err != nil || k.Algorithm != cryptojob.AlgMLDSA65 {
		t.Errorf("a 1952-byte ML-DSA-65 key must parse: %v", err)
	}
}

func TestEveryJobRunsOnTheRealDrivers(t *testing.T) {
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	k := cryptojob.FromECDSA(ec, "g1")
	raw := cryptojob.RawSecret(nil)
	_, sign := cryptojob.Sign(suite.JobSignLongLived, k, nil)
	_, signRequest := cryptojob.SignRequest(k, nil)
	_, seal := cryptojob.Seal(nil, time.Now(), nil, nil)
	_, _, open := cryptojob.Open(nil, time.Now(), nil, nil)
	_, mac := cryptojob.MAC(raw, nil)
	_, keyed := cryptojob.KeyedDigest(raw, nil)
	_, derive := cryptojob.DeriveKey(raw, nil, "", 32)
	_, digest := cryptojob.Digest(nil)
	_, _, newKey := cryptojob.NewSigningKey(suite.JobSignLongLived, cryptojob.AlgMLDSA65, "g1", rand.Reader)
	_, parse := cryptojob.ParsePrivate(cryptojob.AlgMLDSA65, nil, "g1")
	verify := cryptojob.Verify(suite.JobSignLongLived, k.Public(), nil, cryptojob.Signature{})
	verifyRequest := cryptojob.VerifyRequest(k.Public(), nil, cryptojob.Signature{})
	for i, err := range []error{
		sign, verify, signRequest, verifyRequest, seal, open, mac, keyed, derive, digest, newKey, parse,
	} {
		if errors.Is(err, cryptojob.ErrNotBuilt) {
			t.Errorf("job %d still answers the not-built stub: %v", i, err)
		}
		if err != nil && !strings.HasPrefix(err.Error(), "The ") {
			t.Errorf("job %d: %q is not one sentence naming the job", i, err)
		}
	}
	named := &cryptojob.Refusal{
		Job: suite.JobSeal, KeyID: secretID, Reason: "open it with the right key", Err: cryptojob.ErrWrongKey,
	}
	if named.Error() != "The sealing job refused key s1:abc: open it with the right key." {
		t.Errorf("refusal sentence = %q", named.Error())
	}
}

func TestAKeyIsGatedByItsAnnounceTime(t *testing.T) {
	now := time.Now()
	later := now.Add(time.Hour)
	key := keystore.Key{Entry: keystore.Entry{ID: secretID, Algorithm: aesGCM, AnnounceAt: &later}}
	if _, err := key.Signer(now); !errors.Is(err, keystore.ErrNotAnnounced) {
		t.Errorf("Signer before announce: %v", err)
	}
	if _, err := key.Secret(now, false); !errors.Is(err, keystore.ErrNotAnnounced) {
		t.Errorf("Secret for sealing before announce: %v", err)
	}
	if s, err := key.Secret(now, true); err != nil || s.ID() != secretID {
		t.Errorf("Secret for opening before announce: %v", err)
	}
	if _, err := key.Signer(later); errors.Is(err, keystore.ErrNotAnnounced) {
		t.Errorf("Signer after announce is still gated: %v", err)
	}
}
