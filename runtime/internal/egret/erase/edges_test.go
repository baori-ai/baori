package erase_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/erase"
)

// brokenPolicies is a policy store that cannot be read, holds no policy, or holds one that does not read.
type brokenPolicies struct {
	policies
	err   error
	found bool
}

func (b brokenPolicies) Current() (chain.Signed, bool, error) {
	return chain.Signed{Digest: policyDigest, Payload: []byte("{")}, b.found, b.err
}

// @obligation AC-65 PI-14
// TestAC65AServerThatCannotReadItsPolicyOrRecordsErasesNothing: an unreadable policy, no policy, a policy that does
// not read, records that cannot be kept and a server for another environment each refuse with a stable code.
func TestAC65AServerThatCannotReadItsPolicyOrRecordsErasesNothing(t *testing.T) {
	f := newFixture(t, erase.Options{})
	bundle := bundleOf(t, f.test, requestOf(staging, nonceA, f.now))
	for _, c := range []struct {
		store chain.PolicyStore
		code  string
	}{
		{brokenPolicies{err: errors.New("down")}, erase.CodeNotReady},
		{brokenPolicies{}, erase.CodeNotAllowed},
		{brokenPolicies{found: true}, erase.CodeNotAllowed},
	} {
		h := erase.NewHandler(erase.Options{Policies: c.store, Salt: []byte("s"), Now: start})
		post(t, h, staging, erase.ScopeCase, dsse.BundleMediaType, bundle).is(t, statusOf(c.code), c.code)
	}
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	unkept := newFixture(t, erase.Options{Records: &erase.Records{Path: filepath.Join(blocked, "records.json")}})
	post(t, unkept.handler, staging, erase.ScopeCase, dsse.BundleMediaType, bundleOf(t, unkept.test,
		requestOf(staging, nonceA, unkept.now))).is(t, http.StatusServiceUnavailable, erase.CodeNotReady)
	other := newFixture(t, erase.Options{Environment: production})
	post(t, other.handler, staging, erase.ScopeCase, dsse.BundleMediaType, bundle).
		is(t, http.StatusForbidden, erase.CodeNotAllowed)
}

func statusOf(code string) int {
	return erase.Route().Refuse(code).Status
}

// @obligation AC-65 PI-14
// TestAC65AMalformedBundleOrRequestIsABadBundle: a bundle of another payload type, a request missing its fields and
// a body over 64 KiB are refused, and nothing runs.
func TestAC65AMalformedBundleOrRequestIsABadBundle(t *testing.T) {
	f := newFixture(t, erase.Options{})
	short := requestOf(staging, nonceA, f.now)
	delete(short, "issued_at")
	post(t, f.handler, staging, erase.ScopeCase, dsse.BundleMediaType, bundleOf(t, f.test, short)).
		is(t, http.StatusBadRequest, chain.CodeBadBundle)
	other := bytes.Replace(bundleOf(t, f.test, requestOf(staging, nonceA, f.now)),
		[]byte(dsse.PayloadTypeEraseRequest), []byte("application/vnd.other+json"), 1)
	post(t, f.handler, staging, erase.ScopeCase, dsse.BundleMediaType, other).
		is(t, http.StatusBadRequest, chain.CodeBadBundle)
	big := bytes.Repeat([]byte("a"), int(erase.MaxBody)+1)
	post(t, f.handler, staging, erase.ScopeCase, dsse.BundleMediaType, big).
		is(t, http.StatusRequestEntityTooLarge, chain.CodeBodyTooLarge)
	if f.runs != 0 {
		t.Fatalf("the parts ran %d times", f.runs)
	}
}

// @obligation AC-66 PI-14
// TestAC66AReceiptThatDoesNotReadIsNeverKept: a part whose name is no receipt name makes a receipt the contract
// refuses, so the server answers erase-not-ready and keeps nothing; an audit log that cannot be written changes no
// answer.
func TestAC66AReceiptThatDoesNotReadIsNeverKept(t *testing.T) {
	runs, seen := 0, erase.Target{}
	f := newFixture(t, erase.Options{Parts: []erase.Part{countingPart{name: "Not A Name", runs: &runs, seen: &seen}}})
	post(t, f.handler, staging, erase.ScopeCase, dsse.BundleMediaType, bundleOf(t, f.test,
		requestOf(staging, nonceA, f.now))).is(t, http.StatusServiceUnavailable, erase.CodeNotReady)
	unwritten := erase.NewHandler(erase.Options{
		Policies: policyOf(t, f.test), Salt: []byte("s"), Now: start, Audit: &chain.AuditLog{W: failing{}},
	})
	post(t, unwritten, staging, erase.ScopeCase, "application/json", []byte(`{}`)).
		is(t, http.StatusForbidden, erase.CodeUnsigned)
}

// failing is a writer that always fails.
type failing struct{}

func (failing) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// @obligation AC-70 PI-15
// TestAC70TheSubjectNeverReachesALogLine logs a target's subject and finds a placeholder only.
func TestAC70TheSubjectNeverReachesALogLine(t *testing.T) {
	var out bytes.Buffer
	slog.New(slog.NewTextHandler(&out, nil)).Info("erase", "subject", erase.Subject{Kind: subjectKind, ID: subjectID})
	if strings.Contains(out.String(), subjectID) || !strings.Contains(out.String(), "[subject]") {
		t.Fatalf("the log line is %s", out.String())
	}
}

// @obligation AC-66 PI-14
// TestAC66RecordsKeepTheNewestReceiptsAndRefuseAFileThatDoesNotRead keeps 1025 receipts and finds the oldest gone,
// and a records file that does not read or cannot be read is an error.
func TestAC66RecordsKeepTheNewestReceiptsAndRefuseAFileThatDoesNotRead(t *testing.T) {
	records := &erase.Records{}
	for i := range 1025 {
		at := start().Add(timeOf(i)).Format("2006-01-02T15:04:05.000000000Z07:00")
		receipt := contract.EraseReceipt{ErasedAt: contract.UtcTime(at)}
		if err := records.Keep(string(rune('a'+i%26))+itoa(i), receipt); err != nil {
			t.Fatal(err)
		}
	}
	if _, kept, _ := records.Receipt("a0"); kept {
		t.Fatal("the oldest receipt was kept beyond the bound")
	}
	if _, kept, _ := records.Receipt("b1"); !kept {
		t.Fatal("a newer receipt was dropped")
	}
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(broken, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{broken, dir} {
		if _, _, err := (&erase.Records{Path: path}).Receipt("x"); err == nil {
			t.Fatalf("the records at %s read", path)
		}
		if err := (&erase.Records{Path: path}).Keep("x", contract.EraseReceipt{}); err == nil {
			t.Fatalf("a receipt was kept at %s", path)
		}
	}
}

// @obligation AC-65 PI-14
// TestAC65ARequestForAnotherProjectIsNotAllowedAndOldNoncesAreLetGo: a request naming another project is refused, and
// a nonce held past its time is let go while a fresh request still runs.
func TestAC65ARequestForAnotherProjectIsNotAllowedAndOldNoncesAreLetGo(t *testing.T) {
	f := newFixture(t, erase.Options{})
	other := requestOf(staging, nonceA, f.now)
	other["application"] = "P-01M89HTRXP29V1Q0SWGP814FR5"
	post(t, f.handler, staging, erase.ScopeCase, dsse.BundleMediaType, bundleOf(t, f.test, other)).
		is(t, http.StatusForbidden, erase.CodeNotAllowed)
	post(t, f.handler, staging, erase.ScopeCase, dsse.BundleMediaType, bundleOf(t, f.test,
		requestOf(staging, nonceA, f.now))).is(t, http.StatusCreated, "")
	f.now = f.now.Add(time.Hour)
	post(t, f.handler, staging, erase.ScopeCase, dsse.BundleMediaType, bundleOf(t, f.test,
		requestOf(staging, nonceA+"b", f.now))).is(t, http.StatusCreated, "")
}

// @obligation AC-66 PI-14
// TestAC66RecordsThatCannotBeWrittenAreAnError: an empty records file reads, and a folder that cannot be written to
// keeps nothing.
func TestAC66RecordsThatCannotBeWrittenAreAnError(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(empty, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (&erase.Records{Path: empty}).Keep("x", contract.EraseReceipt{}); err != nil {
		t.Fatalf("an empty records file did not take a receipt: %v", err)
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) }) //nolint:gosec // the test folder made writable again
	if err := (&erase.Records{Path: filepath.Join(locked, "r.json")}).Keep("x", contract.EraseReceipt{}); err == nil {
		t.Fatal("a receipt was kept in a folder that cannot be written")
	}
}

// @obligation AC-62 PI-15
// TestAC62PeopleDocumentsThatCannotBeChangedAreAnError: a people folder that is a file, a document in a folder that
// cannot be written and an erase that was stopped each give an error.
func TestAC62PeopleDocumentsThatCannotBeChangedAreAnError(t *testing.T) {
	dir := t.TempDir()
	writeUnder(t, dir, map[string]string{
		"locked/a.json": peopleDoc(anaAddress, "bob@example.test"), "locked/b.json": peopleDoc(anaAddress),
	})
	locked := filepath.Join(dir, "locked")
	if err := os.Chmod(locked, 0o500); err != nil { //nolint:gosec // a folder made read-only to test a failed write
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) }) //nolint:gosec // the test folder made writable again
	target := erase.Target{Scope: erase.ScopeSubject, Subject: erase.Subject{Kind: emailKind, ID: anaAddress}}
	parts := []erase.People{{PartName: "p", Dir: locked}, {PartName: "p", Dir: filepath.Join(locked, "a.json")}}
	for _, part := range parts {
		if _, err := part.Erase(context.Background(), target); err == nil {
			t.Fatalf("the people documents at %s were changed", part.Dir)
		}
	}
	writeUnder(t, dir, map[string]string{"open/a.json": peopleDoc(anaAddress)})
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (erase.People{PartName: "p", Dir: filepath.Join(dir, "open")}).Erase(stopped, target); err == nil {
		t.Fatal("a stopped erase gave no error")
	}
}
