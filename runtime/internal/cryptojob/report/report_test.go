package report_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/report"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
)

const (
	memoryID       = "s1:memory-1"
	shippedVersion = "2026.12"
)

var now = //nolint:gochecknoglobals // one fixed test clock
time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

func schemaFile(t *testing.T) *jsonschema.Schema {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "packages", "contract", "crypto", "crypto-report.schema.json")
	raw, err := os.ReadFile(path) //nolint:gosec // a fixed schema path in the repo
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("crypto-report.schema.json", doc); err != nil {
		t.Fatal(err)
	}
	compiled, err := compiler.Compile("crypto-report.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return compiled
}

func valid(t *testing.T, body []byte) map[string]any {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if err := schemaFile(t).Validate(doc); err != nil {
		t.Fatalf("the report is not valid against crypto-report.schema.json: %v\n%s", err, body)
	}
	return doc.(map[string]any)
}

func shipped(t *testing.T) *suite.Suite {
	t.Helper()
	s, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type material struct{ secret, private []byte }

// seeded makes a store with a memory key and a signing key, both announced, and returns the material it holds.
func seeded(t *testing.T, from time.Time) (keystore.Store, material) {
	t.Helper()
	ctx := context.Background()
	store := keystore.Open(keystore.Memory())
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	memory := keystore.Entry{
		ID: memoryID, Algorithm: "aes-256-gcm", Purpose: keystore.PurposeMemorySeal, Generation: "g1",
		ValidFrom: from,
	}
	signer, private, err := cryptojob.NewSigningKey(suite.JobSignLongLived, cryptojob.AlgMLDSA65, "g1", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signing := keystore.Entry{
		ID: signer.ID(), Algorithm: signer.Algorithm(), Purpose: keystore.PurposeServerSigning, Generation: "g1",
		ValidFrom: from,
	}
	for _, add := range []struct {
		e keystore.Entry
		m []byte
	}{{memory, secret}, {signing, private}} {
		if err := store.Add(ctx, add.e, add.m); err != nil {
			t.Fatal(err)
		}
		if err := store.Announce(ctx, add.e.ID, from); err != nil {
			t.Fatal(err)
		}
	}
	return store, material{secret: secret, private: private}
}

func inputs(t *testing.T, store keystore.Store, agreements ...transit.Agreement) report.Inputs {
	t.Helper()
	vendor, err := suite.Vendor()
	if err != nil {
		t.Fatal(err)
	}
	return report.Inputs{
		Suite: shipped(t), Vendor: vendor, Store: store, Agreements: agreements, Now: now,
		VendorInUse: func(name string) bool { return name == "stripe" },
		KeyStore:    report.KeyStore{Backend: "memory", Persistent: false},
	}
}

func marshal(t *testing.T, r report.Report) []byte {
	t.Helper()
	body, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

//nolint:gocyclo // one proof of one criterion reads clearest as one test
func TestAC72TheReportHoldsEveryFieldAndIsValidAgainstTheSchema(t *testing.T) {
	store, _ := seeded(t, now.Add(-24*time.Hour))
	pq := transit.Observe("guard.internal:8443", transit.ClassBaori,
		tls.ConnectionState{Version: tls.VersionTLS13, CurveID: tls.X25519MLKEM768}, now)
	old := transit.Observe("api.vendor.example:443", transit.ClassVendor,
		tls.ConnectionState{Version: tls.VersionTLS12}, now)
	in := inputs(t, store, pq, old)
	in.Relock = report.RelockState{Running: true, KeyID: memoryID, Remaining: 7}
	in.SingleLockRecords = 3
	strict := suite.Version{Year: 2027, Month: 3}
	in.StrictFloor, in.EffectiveFloor, in.RequestLocks = &strict, strict, 2
	built, err := report.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	doc := valid(t, marshal(t, built))
	for _, field := range []string{
		"suite", "floor", "effectiveFloor", "jobs", "stillAccepted", "vendorSchemes", "spare", "spareText",
		"connections", "keys", "relock", "singleLockRecords", "keyStore", "strict", "generatedAt",
	} {
		if _, found := doc[field]; !found {
			t.Errorf("AC-72: the report has no %q field", field)
		}
	}
	if len(doc["jobs"].([]any)) != len(suite.Jobs()) {
		t.Errorf("AC-72: want every job listed, got %v", doc["jobs"])
	}
	if built.Suite != shippedVersion || built.Floor != shippedVersion || built.EffectiveFloor != "2027.3" ||
		built.Strict.RequestLocks != 2 || *built.Strict.Floor != "2027.3" {
		t.Errorf("AC-72: suite, floor and the stricter setting are wrong: %+v", built)
	}
	if built.SingleLockRecords != 3 || !built.Relock.Running || *built.Relock.KeyID != memoryID {
		t.Errorf("AC-72: relock or single-lock count wrong: %+v", built.Relock)
	}
}

//nolint:gocognit,gocyclo // one proof of one criterion reads clearest as one test
func TestAC72EachJobNamesItsAlgorithmAndVendorSchemesShowUse(t *testing.T) {
	built, err := report.Build(inputs(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	algorithms := map[string]string{}
	for _, job := range built.Jobs {
		algorithms[job.Job] = job.Algorithm
	}
	want := map[string]string{
		"transit": "x25519-mlkem768", "signing.longLived": "ecdsa-p256-sha256+ml-dsa-65",
		"signing.request": "ecdsa-p256-sha256", "sealing": "aes-256-gcm", "mac": "hmac-sha256",
		"keyedDigest": "hmac-sha256", "kdf": "hkdf-sha256", "digest": "sha256",
	}
	for job, algorithm := range want {
		if algorithms[job] != algorithm {
			t.Errorf("AC-72: job %s want %s, got %q", job, algorithm, algorithms[job])
		}
	}
	if len(built.StillAccepted) != 1 || built.StillAccepted[0].EndDate != "2027-06-30" {
		t.Errorf("AC-72: stillAccepted wrong: %+v", built.StillAccepted)
	}
	used := 0
	for _, scheme := range built.VendorSchemes {
		if scheme.InUse {
			used++
			if scheme.Name != "stripe" {
				t.Errorf("AC-72: only stripe is in use, got %s", scheme.Name)
			}
		}
	}
	if used != 1 || len(built.VendorSchemes) < 5 {
		t.Errorf("AC-72: vendor schemes wrong: %d in use of %d", used, len(built.VendorSchemes))
	}
	if built.Spare != nil || built.SpareText != "no spare yet" {
		t.Errorf("AC-72: spare must be null with the words %q: %+v %q", "no spare yet", built.Spare, built.SpareText)
	}
}

func TestAC72AConnectionNotSeenYetIsNotShownAsWhatTheSuiteWants(t *testing.T) {
	built, err := report.Build(inputs(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if built.Connections == nil || len(built.Connections) != 0 {
		t.Fatalf("AC-72: no agreement yet must be an empty list, got %+v", built.Connections)
	}
	body := string(marshal(t, built))
	if !strings.Contains(body, `"connections":[]`) {
		t.Errorf("AC-72: connections must print as an empty list: %s", body)
	}
	valid(t, []byte(body))
	if strings.Contains(body, "mlkem") && !strings.Contains(body, `"transit"`) {
		t.Errorf("AC-72: the suite's key exchange leaked into the connections: %s", body)
	}
}

//nolint:gocyclo // one proof of one criterion reads clearest as one test
func TestAC72ConnectionsShowWhatWasReallyAgreed(t *testing.T) {
	pq := transit.Observe("guard.internal:8443", transit.ClassBaori,
		tls.ConnectionState{Version: tls.VersionTLS13, CurveID: tls.X25519MLKEM768}, now)
	old := transit.Observe("https://api.vendor.example/v1", transit.ClassVendor,
		tls.ConnectionState{Version: tls.VersionTLS12}, now)
	odd := transit.Agreement{Destination: "x", Class: "weird", TLSVersion: "0x0304", At: now}
	built, err := report.Build(inputs(t, nil, pq, old, odd))
	if err != nil {
		t.Fatal(err)
	}
	valid(t, marshal(t, built))
	if len(built.Connections) != 2 {
		t.Fatalf("AC-72: want the two readable agreements, got %+v", built.Connections)
	}
	byClass := map[string]report.Connection{}
	for _, c := range built.Connections {
		byClass[c.Class] = c
	}
	baori, vendor := byClass["baori"], byClass["vendor"]
	if baori.TLSVersion != "1.3" || baori.KeyExchange != "X25519MLKEM768" || !baori.PostQuantum {
		t.Errorf("AC-72: Baori connection wrong: %+v", baori)
	}
	if vendor.TLSVersion != "1.2" || vendor.PostQuantum || vendor.KeyExchange != "not-recorded" {
		t.Errorf("AC-72: a TLS 1.2 vendor must show 1.2 and no post-quantum: %+v", vendor)
	}
	if strings.ContainsAny(vendor.Destination, "/") {
		t.Errorf("AC-72: destination not cleaned: %q", vendor.Destination)
	}
	if got := old.Summary(); got != "TLS 1.2, no post-quantum" {
		t.Errorf("AC-72: summary %q", got)
	}
}

//nolint:gocognit,gocyclo // one proof of one criterion reads clearest as one test
func TestAC72RotationStateComesFromTheKeyStore(t *testing.T) {
	from := now.Add(-100 * 24 * time.Hour)
	store, _ := seeded(t, from)
	built, err := report.Build(inputs(t, store))
	if err != nil {
		t.Fatal(err)
	}
	valid(t, marshal(t, built))
	if len(built.Keys) != 2 {
		t.Fatalf("AC-72: want two keys, got %+v", built.Keys)
	}
	for _, key := range built.Keys {
		if key.NextChangeDue == nil || key.AnnounceAt == nil {
			t.Fatalf("AC-72: dates missing: %+v", key)
		}
		switch key.Purpose {
		case "server-signing":
			if !key.Overdue || !key.NextChangeDue.Equal(from.Add(90*24*time.Hour)) {
				t.Errorf("AC-72: a 100-day-old server key is overdue after 90 days: %+v", key)
			}
		case "memory-seal":
			if key.Overdue || !key.NextChangeDue.Equal(from.Add(365*24*time.Hour)) {
				t.Errorf("AC-72: a 100-day-old memory key is not due yet: %+v", key)
			}
		}
	}
}

func TestAC72NoKeyMaterialAppearsInTheReport(t *testing.T) {
	store, held := seeded(t, now.Add(-time.Hour))
	built, err := report.Build(inputs(t, store))
	if err != nil {
		t.Fatal(err)
	}
	body := marshal(t, built)
	valid(t, body)
	for _, bytesOf := range [][]byte{held.secret, held.private} {
		for _, form := range []string{
			string(bytesOf), hex.EncodeToString(bytesOf), base64.StdEncoding.EncodeToString(bytesOf),
			base64.RawURLEncoding.EncodeToString(bytesOf),
		} {
			if strings.Contains(string(body), form) {
				t.Fatal("AC-72: the report holds key material")
			}
		}
	}
}
