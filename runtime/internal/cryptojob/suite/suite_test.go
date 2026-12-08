package suite_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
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
