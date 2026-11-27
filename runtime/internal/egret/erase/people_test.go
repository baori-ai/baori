package erase_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/erase"
)

// The person a people document erase names, the part and the kind.
const (
	anaAddress = "ana@example.test"
	peoplePart = "people_documents"
	emailKind  = "email"
)

// peopleDoc is a kept people document listing the addresses, with its signed payload and bundle.
func peopleDoc(addresses ...string) string {
	return `{"project":"acme","environment":"staging","people":["` + strings.Join(addresses, `","`) +
		`"],"payload":"c2lnbmVk","bundle":"YnVuZGxl"}`
}

// @obligation AC-62 PI-15
// TestAC62APeopleDocumentLosesOnlyThePersonsAddress erases ana: a document naming only her goes, a document naming
// her and bob keeps bob and drops the signed bytes that held her, and a document naming bob alone stays as it was.
func TestAC62APeopleDocumentLosesOnlyThePersonsAddress(t *testing.T) {
	dir := t.TempDir()
	writeUnder(t, dir, map[string]string{
		"only.json": peopleDoc(anaAddress), "both.json": peopleDoc("Ana@Example.test", "bob@example.test"),
		"bob.json": peopleDoc("bob@example.test"), "notes.txt": anaAddress, "broken.json": "{",
	})
	if err := os.Mkdir(filepath.Join(dir, "sub.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	part := erase.People{PartName: peoplePart, Dir: dir}
	target := erase.Target{Scope: erase.ScopeSubject, Subject: erase.Subject{Kind: emailKind, ID: anaAddress}}
	if n, err := part.Erase(context.Background(), target); n != 2 || err != nil || part.Name() != peoplePart {
		t.Fatalf("the erase reached %d documents: %v", n, err)
	}
	both := readUnder(t, dir, "both.json")
	if readUnder(t, dir, "only.json") != "" || strings.Contains(strings.ToLower(both), "ana@") ||
		strings.Contains(both, "payload") || !strings.Contains(both, "bob@example.test") {
		t.Fatalf("the documents are only=%q both=%q", readUnder(t, dir, "only.json"), both)
	}
	if readUnder(t, dir, "bob.json") != peopleDoc("bob@example.test") {
		t.Fatal("a document that does not name the person changed")
	}
}

// @obligation AC-62 PI-15
// TestAC62APeopleDocumentIsNeverSearchedForACaseOrAShortId: a case erase, a missing folder and the ids 1 and
// production reach no document.
func TestAC62APeopleDocumentIsNeverSearchedForACaseOrAShortId(t *testing.T) {
	dir := t.TempDir()
	writeUnder(t, dir, map[string]string{"a.json": `{"environment":"production","people":["1@example.test"]}`})
	part := erase.People{PartName: peoplePart, Dir: dir}
	targets := []erase.Target{{Scope: erase.ScopeCase, Fingerprint: caseDigest}}
	for _, id := range []string{"1", "production"} {
		targets = append(targets, erase.Target{Scope: erase.ScopeSubject, Subject: erase.Subject{Kind: emailKind, ID: id}})
	}
	for _, target := range targets {
		if n, err := part.Erase(context.Background(), target); n != 0 || err != nil {
			t.Fatalf("%+v reached %d documents: %v", target.Scope, n, err)
		}
	}
	missing := erase.People{PartName: peoplePart, Dir: filepath.Join(dir, "none")}
	if n, err := missing.Erase(context.Background(), targets[1]); n != 0 || err != nil {
		t.Fatalf("a missing folder reached %d: %v", n, err)
	}
}
