package erase_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/erase"
)

// runLogs is the receipt name of the run logs part.
const runLogs = "run_logs"

// writeUnder writes each file under dir by its slash path.
func writeUnder(t *testing.T, dir string, files map[string]string) {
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

func readUnder(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name))) //nolint:gosec // a file the test wrote
	if err != nil {
		return ""
	}
	return string(raw)
}

// @obligation AC-69 PI-15
// TestAC69AFilesPartRemovesOnlyTheRecordsThatHoldTheCaseOrTheSubject erases a case, then a subject by the digest the
// guard gave: each removes only the records holding its target, a file keeps the other people's records, and a file
// that holds the subject's raw id is never searched.
func TestAC69AFilesPartRemovesOnlyTheRecordsThatHoldTheCaseOrTheSubject(t *testing.T) {
	dir := t.TempDir()
	writeUnder(t, dir, map[string]string{
		"staging/case.json":    `{"case":"` + caseDigest + `"}`,
		"staging/subject.json": `{"who":"` + registryDigest + `"}`,
		"staging/mixed.json":   `[{"who":"` + registryDigest + `"},{"who":"bob"}]`,
		"staging/raw.json":     `{"customer":"` + subjectID + `"}`,
	})
	part := erase.Files{PartName: runLogs, Dir: dir}
	ctx := context.Background()
	if n, err := part.Erase(ctx, erase.Target{Scope: erase.ScopeCase, Fingerprint: caseDigest}); n != 1 || err != nil {
		t.Fatalf("the case erase removed %d records: %v", n, err)
	}
	subject := erase.Target{
		Scope: erase.ScopeSubject, Subject: erase.Subject{Kind: subjectKind, ID: subjectID}, Digest: registryDigest,
	}
	if n, err := part.Erase(ctx, subject); n != 2 || err != nil || part.Name() != runLogs {
		t.Fatalf("the subject erase removed %d records: %v", n, err)
	}
	if got := readUnder(t, dir, "staging/mixed.json"); got != `[{"who":"bob"}]` {
		t.Fatalf("the mixed file kept %q, want the other person's record only", got)
	}
	if readUnder(t, dir, "staging/raw.json") == "" || readUnder(t, dir, "staging/subject.json") != "" {
		t.Fatal("the raw id was searched, or the subject's file stayed")
	}
}

// @obligation AC-69 PI-15
// TestAC69ShortOrCommonIdsNeverEraseAnotherPersonsRunLog erases subjects with the ids production and 1: run logs that
// hold "environment":"production" and a count of "1" for other people all stay.
func TestAC69ShortOrCommonIdsNeverEraseAnotherPersonsRunLog(t *testing.T) {
	dir := t.TempDir()
	writeUnder(t, dir, map[string]string{
		"staging/a.json":  `{"environment":"production","run_id":"r-1","count":"1"}`,
		"staging/b.jsonl": `{"environment":"production"}` + "\n" + `{"id":"1"}` + "\n",
	})
	part := erase.Files{PartName: runLogs, Dir: dir}
	for _, id := range []string{"production", "1"} {
		target := erase.Target{Scope: erase.ScopeSubject, Subject: erase.Subject{Kind: subjectKind, ID: id}}
		if n, err := part.Erase(context.Background(), target); n != 0 || err != nil {
			t.Fatalf("erasing %s removed %d records: %v", id, n, err)
		}
	}
	if readUnder(t, dir, "staging/a.json") == "" || readUnder(t, dir, "staging/b.jsonl") == "" {
		t.Fatal("another person's run log was removed")
	}
}

// @obligation AC-69 PI-15
// TestAC69AFilesPartWithNothingToFindErasesNothing: a missing folder, no folder and a subject with no digest remove
// nothing.
func TestAC69AFilesPartWithNothingToFindErasesNothing(t *testing.T) {
	ctx := context.Background()
	subject := erase.Target{Scope: erase.ScopeSubject, Subject: erase.Subject{Kind: subjectKind, ID: subjectID}}
	for _, part := range []erase.Files{{PartName: "a", Dir: filepath.Join(t.TempDir(), "none")}, {PartName: "b"}} {
		if n, err := part.Erase(ctx, subject); n != 0 || err != nil {
			t.Fatalf("%s erased %d: %v", part.Name(), n, err)
		}
	}
}
