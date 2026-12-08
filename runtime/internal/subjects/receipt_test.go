package subjects_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// stubStore is a store a module keeps personal data in, known to the erase only by registering itself.
type stubStore struct {
	name string
	rows map[string]int
}

func (s *stubStore) Name() string { return s.name }

func (s *stubStore) Show(_ context.Context, _, kind, digest string) ([]map[string]any, error) {
	shown := []map[string]any{}
	for range s.rows[kind+":"+digest] {
		shown = append(shown, map[string]any{"row": "kept"})
	}
	return shown, nil
}

func (s *stubStore) Erase(_ context.Context, _, kind, digest string) (int, error) {
	removed := s.rows[kind+":"+digest]
	delete(s.rows, kind+":"+digest)
	return removed, nil
}

// registered registers a stub store holding the subject in three rows, and takes it out after the test.
func registered(t *testing.T, k kept) *stubStore {
	t.Helper()
	digest := memorytest.Digest(t, k.service.Memory.Key, customer, c42)
	stub := &stubStore{name: "momo lessons", rows: map[string]int{customer + ":" + digest: 3}}
	subjects.Register(stub)
	t.Cleanup(func() { subjects.Unregister(stub.name) })
	return stub
}

// @obligation AC-69 PI-15
// TestAC69AStoreRegisteredByAStubModuleIsErasedWithNoCommandChange registers a store the service was never built with:
// show lists its rows and erase removes them, through the same Show and Erase.
func TestAC69AStoreRegisteredByAStubModuleIsErasedWithNoCommandChange(t *testing.T) {
	k := keptAbout(t)
	stub := registered(t, k)
	asked := subjects.Asked{Kind: customer, ID: c42}
	shown, err := k.service.Show(context.Background(), asked)
	if err != nil || len(shown.Parts[stub.name]) != 3 {
		t.Fatalf("show gave %+v (%v), want the registered store's three rows", shown.Parts, err)
	}
	erased, err := k.service.Erase(context.Background(), asked)
	if err != nil || erased.Parts[stub.name] != 3 || len(stub.rows) != 0 {
		t.Fatalf("erase gave %+v (%v), left %v", erased.Parts, err, stub.rows)
	}
	subjects.Register(stub)
	if got := subjects.Registered(); len(got) != 1 {
		t.Fatalf("registering the same store again gave %d parts, want 1", len(got))
	}
}

// writeFiles writes each file under dir by its slash path.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// @obligation AC-69 PI-15
// TestAC69FilesPartErasesTheServerFilesThatNameTheSubject covers the server's run logs, shadow answers and held
// messages: a record naming the subject's digest or one of its runs goes, a sealed file is opened first, a file with
// other people's records keeps them, and a file that only holds the raw id is never searched.
func TestAC69FilesPartErasesTheServerFilesThatNameTheSubject(t *testing.T) {
	k := keptAbout(t)
	dir := t.TempDir()
	digest := memorytest.Digest(t, k.service.Memory.Key, customer, c42)
	writeFiles(t, dir, map[string]string{
		"run-logs/stage/1.json": `{"run_id":"` + runID + `","steps":[]}`,
		"run-logs/stage/2.json": `{"run_id":"` + other + `","steps":[]}`,
		"shadow/a.jsonl": `{"run":"x","input":{"c":"` + digest + `"}}` + "\n" +
			`{"run":"y","input":{"c":"bob"}}` + "\n",
		"held/2.held":    "sealed:" + `{"to":"` + digest + `"}`,
		"cases/raw.json": `{"customer":"` + c42 + `"}`,
	})
	opened := func(raw []byte) ([]byte, error) { return bytes.TrimPrefix(raw, []byte("sealed:")), nil }
	k.service.Parts = append(k.service.Parts, subjects.FilesPart{PartName: "server files", Dir: dir},
		subjects.FilesPart{PartName: "held", Dir: filepath.Join(dir, "held"), Open: opened},
		subjects.FilesPart{PartName: "missing folder", Dir: filepath.Join(dir, "none")})
	erased, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42})
	parts := erased.Parts
	if err != nil || parts["server files"] != 2 || parts["held"] != 1 || parts["missing folder"] != 0 {
		t.Fatalf("erase gave %+v (%v), want the run log, the shadow answer and the held message", erased.Parts, err)
	}
	for _, kept := range []string{"run-logs/stage/2.json", "cases/raw.json"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(kept))); err != nil {
			t.Fatalf("%s, which does not name the subject's digest or runs, was removed: %v", kept, err)
		}
	}
	left, _ := os.ReadFile(filepath.Join(dir, "shadow", "a.jsonl")) //nolint:gosec // a file the test wrote
	if string(left) != `{"run":"y","input":{"c":"bob"}}`+"\n" {
		t.Fatalf("the shadow file kept %q, want only the other person's answer", left)
	}
}

// @obligation AC-69 PI-15
// TestAC69ShortOrCommonIdsNeverEraseOtherPeoplesFiles erases subjects whose ids are production and 1: run logs that
// hold "environment":"production" or a count of 1 for other people stay, since only the salted digest is matched.
func TestAC69ShortOrCommonIdsNeverEraseOtherPeoplesFiles(t *testing.T) {
	k := keptAbout(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.json": `{"environment":"production","run_id":"r-9","count":"1"}`,
		"b.json": `[{"environment":"production"},{"id":"1"}]`,
	})
	k.service.Parts = []hooks.SubjectPart{subjects.FilesPart{PartName: "run logs", Dir: dir}}
	for _, id := range []string{"production", "1"} {
		erased, err := k.service.Erase(context.Background(), subjects.Asked{Kind: "customer", ID: id})
		if err != nil || erased.Parts["run logs"] != 0 {
			t.Fatalf("erasing %s gave %+v (%v), want nothing removed", id, erased.Parts, err)
		}
	}
	if left, _ := os.ReadDir(dir); len(left) != 2 {
		t.Fatalf("%d files left, want both", len(left))
	}
}

// @obligation AC-69
// TestAC69ShowListsTheFilesThatHoldTheSubject shows a file by its path only, and a sealed file that cannot be opened
// fails the show with the part named.
func TestAC69ShowListsTheFilesThatHoldTheSubject(t *testing.T) {
	k := keptAbout(t)
	dir := t.TempDir()
	digest := memorytest.Digest(t, k.service.Memory.Key, customer, c42)
	writeFiles(t, dir, map[string]string{"logs/1.json": `{"who":"` + digest + `"}`, "logs/2.json": `{"who":"bob"}`})
	k.service.Parts = []hooks.SubjectPart{subjects.FilesPart{PartName: "run logs", Dir: dir}}
	shown, err := k.service.Show(context.Background(), subjects.Asked{Kind: customer, ID: c42})
	if err != nil || len(shown.Parts["run logs"]) != 1 || shown.Parts["run logs"][0]["file"] != "logs/1.json" {
		t.Fatalf("show gave %+v (%v)", shown.Parts, err)
	}
	broken := func([]byte) ([]byte, error) { return nil, errors.New("no key") }
	k.service.Parts = []hooks.SubjectPart{subjects.FilesPart{PartName: "held", Dir: dir, Open: broken}}
	if _, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42}); err == nil ||
		!strings.Contains(err.Error(), "held") {
		t.Fatalf("a sealed file that cannot be opened gave %v", err)
	}
}

// heldCopies is a holder of copies the erase cannot reach: signed releases and a backup, each with its date.
type heldCopies struct{}

func (heldCopies) Held(context.Context, time.Time) ([]contract.EraseReceiptHeldCopyDef, error) {
	return []contract.EraseReceiptHeldCopyDef{
		{Where: "signed_release", Until: "2027-01-05T00:00:00Z"},
		{Where: "signed_release", Until: "2027-01-08T00:00:00Z"},
		{Where: "backup", Until: "2027-01-12T00:00:00Z"},
	}, nil
}

// @obligation AC-70 PI-15
// TestAC70TheReceiptNamesNoPersonAndListsWhatStillHoldsThem reads the receipt of a subject erase: it passes
// erase-receipt.json, holds the salted fingerprint and not the digest, names no email, id or name, lists every part
// and the signed releases and backup that still hold the subject with their dates.
func TestAC70TheReceiptNamesNoPersonAndListsWhatStillHoldsThem(t *testing.T) {
	k := keptAbout(t)
	stub := registered(t, k)
	salt := []byte("fake-erase-salt")
	receipt, err := k.service.EraseWithReceipt(context.Background(), subjects.Asked{Kind: customer, ID: c42},
		subjects.ReceiptOptions{Ref: "erase-ref-0001", Salt: salt, Holders: []subjects.Holder{heldCopies{}}})
	if err != nil {
		t.Fatal(err)
	}
	raw := shapedReceipt(t, receipt)
	digest := memorytest.Digest(t, k.service.Memory.Key, customer, c42)
	for _, personal := range []string{c42, ann, digest, "Ann"} {
		if bytes.Contains(raw, []byte(personal)) {
			t.Errorf("the receipt holds %q: %s", personal, raw)
		}
	}
	fingerprint := memorytest.Fingerprint(t, salt, customer, digest)
	if receipt.SubjectFingerprint != fingerprint || receipt.RequestRef != "erase-ref-0001" {
		t.Errorf("the receipt names %s by %s", receipt.RequestRef, receipt.SubjectFingerprint)
	}
	listsWhatRemains(t, receipt, stub)
}

// listsWhatRemains checks the receipt lists the registered store's erased rows and the copies that still hold the
// subject with their dates.
func listsWhatRemains(t *testing.T, receipt contract.EraseReceipt, stub *stubStore) {
	t.Helper()
	if !slices.ContainsFunc(receipt.Parts, func(p contract.EraseReceiptErasedPartDef) bool {
		return p.Part == "momo_lessons" && p.Erased == 3
	}) || len(stub.rows) != 0 {
		t.Errorf("the receipt parts %+v do not list the registered store", receipt.Parts)
	}
	if len(receipt.StillHeld) != 3 || receipt.StillHeld[2].Until != "2027-01-12T00:00:00Z" {
		t.Errorf("the receipt still holds %+v, want two signed releases and a backup with dates", receipt.StillHeld)
	}
}

// shapedReceipt gives the receipt's JSON after checking it passes erase-receipt.json.
func shapedReceipt(t *testing.T, receipt contract.EraseReceipt) []byte {
	t.Helper()
	raw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	checker, err := contract.New(contract.Writer)
	if err != nil {
		t.Fatal(err)
	}
	if err := checker.CheckBytes("erase-receipt", "", raw); err != nil {
		t.Fatalf("the receipt fails erase-receipt.json: %v\n%s", err, raw)
	}
	return raw
}

// @obligation AC-70 PI-15
// TestAC70AGuardWithNoSaltWritesNoReceiptAndErasesNothing fails closed: with no salt the fingerprint could be
// traced, so nothing is erased.
func TestAC70AGuardWithNoSaltWritesNoReceiptAndErasesNothing(t *testing.T) {
	k := keptAbout(t)
	stub := registered(t, k)
	_, err := k.service.EraseWithReceipt(context.Background(), subjects.Asked{Kind: customer, ID: c42},
		subjects.ReceiptOptions{Ref: "erase-ref-0002"})
	if !errors.Is(err, subjects.ErrNoSalt) || len(stub.rows) != 1 {
		t.Fatalf("an erase with no salt gave %v and left %v", err, stub.rows)
	}
}

// failingHolder cannot list its copies.
type failingHolder struct{ name string }

func (failingHolder) Held(context.Context, time.Time) ([]contract.EraseReceiptHeldCopyDef, error) {
	return nil, errors.New("the backup catalogue is down")
}

// @obligation AC-70 PI-15
// TestAC70AReceiptIsNeverWrittenWithoutTheCopiesThatStillHoldTheSubject: a registered holder that cannot list its
// copies fails the receipt with a next step, so a receipt never claims a fuller erase than was done. A part name
// with spaces or a leading digit becomes a receipt name.
func TestAC70AReceiptIsNeverWrittenWithoutTheCopiesThatStillHoldTheSubject(t *testing.T) {
	k := keptAbout(t)
	remove := subjects.RegisterHolder(failingHolder{name: "backups"})
	_, err := k.service.EraseWithReceipt(context.Background(), subjects.Asked{Kind: customer, ID: c42},
		subjects.ReceiptOptions{Ref: "erase-ref-0003", Salt: []byte("fake-erase-salt")})
	remove()
	if err == nil || !strings.Contains(err.Error(), "erase again") {
		t.Fatalf("a holder that cannot list gave %v, want a refusal that says to erase again", err)
	}
	stub := &stubStore{name: "2 Held Messages!", rows: map[string]int{}}
	subjects.Register(stub)
	t.Cleanup(func() { subjects.Unregister(stub.name) })
	receipt, err := k.service.EraseWithReceipt(context.Background(), subjects.Asked{Kind: customer, ID: c42},
		subjects.ReceiptOptions{Ref: "erase-ref-0004", Salt: []byte("fake-erase-salt")})
	if err != nil {
		t.Fatal(err)
	}
	shapedReceipt(t, receipt)
	if receipt.Parts[len(receipt.Parts)-1].Part != "part_2_held_messages" || len(receipt.StillHeld) != 0 {
		t.Fatalf("the receipt gave %+v", receipt)
	}
}

// @obligation AC-6
// TestAnEmptyReceiptSaltGivesAnErrorNotAFingerprint proves the fingerprint refuses an empty salt, so no two subjects
// share a fingerprint, and gives a sha256 fingerprint for a real salt.
func TestAnEmptyReceiptSaltGivesAnErrorNotAFingerprint(t *testing.T) {
	got, err := subjects.Fingerprint(nil, customer, "hmac-sha256:aa")
	if !errors.Is(err, subjects.ErrEmptySalt) || got != "" {
		t.Fatalf("an empty salt gave %q, %v", got, err)
	}
	salt := []byte("a salt of its own")
	got, err = subjects.Fingerprint(salt, customer, "hmac-sha256:aa")
	if err != nil || len(got) != len("sha256:")+64 || !strings.HasPrefix(string(got), "sha256:") {
		t.Fatalf("a real salt gave %q, %v", got, err)
	}
}
