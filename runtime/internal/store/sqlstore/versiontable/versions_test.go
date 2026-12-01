package versiontable_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/hooks/hookstest"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/versiontable"
)

func embeddedStore(t *testing.T) *sqlstore.Store {
	t.Helper()
	s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatalf("opening the embedded store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.Store
}

func postgresStore(t *testing.T) *sqlstore.Store {
	t.Helper()
	address := conformance.PostgresURL(t)
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	name := "baori_versions_" + hex.EncodeToString(random)
	admin, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("opening the server: %v", err)
	}
	if _, err := admin.ExecContext(context.Background(), `CREATE SCHEMA `+name); err != nil {
		t.Fatalf("creating a schema: %v", err)
	}
	parsed, _ := url.Parse(address)
	query := parsed.Query()
	query.Set("search_path", name)
	parsed.RawQuery = query.Encode()
	s, err := postgres.Open(context.Background(), "store", parsed.String(), postgres.DefaultPool())
	if err != nil {
		t.Fatalf("opening the Postgres store: %v", err)
	}
	t.Cleanup(func() {
		_ = s.Close()
		_, _ = admin.ExecContext(context.Background(), `DROP SCHEMA `+name+` CASCADE`)
		_ = admin.Close()
	})
	return s.Store
}

func bothStores(t *testing.T, check func(t *testing.T, fresh func(t *testing.T) *sqlstore.Store)) {
	t.Helper()
	t.Run("embedded", func(t *testing.T) { check(t, embeddedStore) })
	t.Run("postgres", func(t *testing.T) { check(t, postgresStore) })
}

const (
	policies = "policies"
	seen     = "seen"
	old      = "old"
	acme     = "acme"
)

func ref(entry string) hooks.EntryRef {
	return hooks.EntryRef{Tenant: acme, Family: hooks.FamilyKnowledge, Set: policies, Entry: entry}
}

// summary is a kept version as one line: its version, undo, lesson, evidence, subject, second and body.
func summary(v hooks.Version) string {
	return fmt.Sprintf("v%d undo %d %s %v %s at %d %s", v.Version, v.UndoOf, v.Provenance.Lesson,
		v.Provenance.Evidence, v.SubjectDigest, v.At.Second(), v.Body)
}

// entriesOf is each version of a page as entry@version.
func entriesOf(page []hooks.Version) string {
	parts := make([]string, 0, len(page))
	for _, v := range page {
		parts = append(parts, v.Ref.Entry+"@"+strconv.Itoa(v.Version))
	}
	return strings.Join(parts, " ")
}

func record(t *testing.T, versions hooks.Versions, kept ...hooks.Version) {
	t.Helper()
	for _, v := range kept {
		if err := versions.Record(context.Background(), v); err != nil {
			t.Fatal(err)
		}
	}
}

func versionOf(r hooks.EntryRef, n int) hooks.Version {
	return hooks.Version{
		Ref: r, Version: n, Body: json.RawMessage(`{"n":` + strconv.Itoa(n) + `}`),
		Provenance: hooks.Provenance{
			Origin: hooks.OriginLearned, State: hooks.StateApproved, Lesson: "L-1", ApprovedBy: "ops-lead",
			Evidence: []string{seen}, Run: "run_momo",
		},
		SubjectKind: "customer", SubjectDigest: "d1", At: time.Date(2026, 11, 22, 9, 0, n, 0, time.UTC),
	}
}

// @obligation AC-38
// TestTheRunDatabaseVersionsPassTheHooksConformance runs the one Versions suite the in-memory fake passes over the
// entry versions of the embedded store and of Postgres.
func TestTheRunDatabaseVersionsPassTheHooksConformance(t *testing.T) {
	bothStores(t, passesTheSuite)
}

func passesTheSuite(t *testing.T, fresh func(t *testing.T) *sqlstore.Store) {
	t.Helper()
	hookstest.RunVersions(t, hookstest.VersionsHarness{Fresh: func(t *testing.T) hooks.Versions {
		t.Helper()
		return versiontable.Of(fresh(t))
	}})
}

// @obligation AC-38
// TestTheLastTenVersionsAreKept writes one entry twelve times on both stores and lists exactly its last ten
// versions, each read back with its provenance, subject and undo.
func TestTheLastTenVersionsAreKept(t *testing.T) {
	bothStores(t, keepsTheLastTen)
}

func keepsTheLastTen(t *testing.T, fresh func(t *testing.T) *sqlstore.Store) {
	t.Helper()
	versions, r := versiontable.Of(fresh(t)), ref("refunds")
	for n := 1; n <= 12; n++ {
		v := versionOf(r, n)
		v.UndoOf = n - 2
		record(t, versions, v)
	}
	kept, err := versions.List(context.Background(), r, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got := entriesOf(kept); got != "refunds@12 refunds@11 refunds@10 refunds@9 refunds@8 refunds@7 refunds@6 "+
		"refunds@5 refunds@4 refunds@3" {
		t.Fatalf("listing gave %s, want versions 12 down to 3", got)
	}
	if got := summary(kept[0]); got != `v12 undo 10 L-1 [seen] d1 at 12 {"n":12}` {
		t.Errorf("the newest version read back as %s", got)
	}
}

// @obligation AC-33
// TestDocumentsBeforeVersion14StayReadable stores a document as every document before version 14 was stored, with no
// learning block, on both stores: its learned columns are NULL, and a search through the hooks layer reads it.
func TestDocumentsBeforeVersion14StayReadable(t *testing.T) {
	bothStores(t, staysReadable)
}

func staysReadable(t *testing.T, fresh func(t *testing.T) *sqlstore.Store) {
	t.Helper()
	ctx, s := context.Background(), fresh(t)
	driver := s.Knowledge("run-database")
	doc := kwire.Document{Set: policies, Source: "folder", Document: old, Version: "1", Passages: []kwire.Passage{{
		Text: "refunds take five days", Address: old, Document: old, DataClass: "internal", Version: "1",
	}}}
	if _, _, err := driver.StoreDocument(ctx, knowledge.Tenant, doc); err != nil {
		t.Fatal(err)
	}
	db, _, q := s.TableParts()
	var nulls int
	err := db.QueryRowContext(ctx, q(`SELECT COUNT(*) FROM knowledge_documents WHERE document = ? AND origin IS NULL
		AND state IS NULL AND lesson IS NULL AND approved_by IS NULL AND evidence IS NULL
		AND entry_version IS NULL`), old).Scan(&nulls)
	if err != nil || nulls != 1 {
		t.Fatalf("the document's learned columns are not all NULL: %d (%v)", nulls, err)
	}
	layer := hooks.New(nil, driver, versiontable.Of(s), nil)
	found, err := layer.SearchWords(ctx, kwire.Search{Tenant: knowledge.Tenant, Set: policies, Words: "refunds"})
	if err != nil || len(found) != 1 || !hooks.ReadablePassage(found[0]) {
		t.Errorf("the document before version 14 read as %+v (%v)", found, err)
	}
}

// TestTheLearnedColumnsCarryALearnedDocumentsBlock writes the learning block of a learned document into the version
// 14 columns.
func TestTheLearnedColumnsCarryALearnedDocumentsBlock(t *testing.T) {
	ctx, s := context.Background(), embeddedStore(t)
	doc := kwire.Document{Set: policies, Source: "learned", Document: "new", Version: "1", Learning: &kwire.Learning{
		State: hooks.StateWaiting, Origin: string(hooks.OriginLearned), Lesson: "L-2", ApprovedBy: "ops-lead",
		Evidence: []string{seen}, EntryVersion: 3,
	}}
	if _, _, err := s.Knowledge("run-database").StoreDocument(ctx, knowledge.Tenant, doc); err != nil {
		t.Fatal(err)
	}
	db, _, _ := s.TableParts()
	var state, evidence string
	var version int
	err := db.QueryRowContext(ctx, `SELECT state, evidence, entry_version FROM knowledge_documents
		WHERE document = 'new'`).Scan(&state, &evidence, &version)
	if err != nil || state != hooks.StateWaiting || evidence != `["seen"]` || version != 3 {
		t.Errorf("the learned columns hold %q %q %d (%v)", state, evidence, version, err)
	}
}

// @obligation AC-39
// TestTheLearnedEntriesAndTheSubjectPartAreScopedToTheirTenant pages learned entries, refuses a forged or foreign
// cursor, and shows and erases one subject's versions in its tenant only.
func TestTheLearnedEntriesAndTheSubjectPartAreScopedToTheirTenant(t *testing.T) {
	ctx, versions := context.Background(), versiontable.Of(embeddedStore(t))
	record(t, versions, versionOf(ref("a"), 1), versionOf(ref("b"), 1), versionOf(ref("b"), 2))
	page, next, err := versions.Learned(ctx, acme, "", "", 0)
	if got := entriesOf(page); err != nil || next != "" || got != "a@1 b@2" {
		t.Errorf("the learned entries gave %s %q %v", got, next, err)
	}
	for _, cursor := range []string{"!!", hooks.EntryRef{Tenant: "other", Family: hooks.FamilyMemory}.ID()} {
		_, _, err := versions.Learned(ctx, acme, "", cursor, 1)
		wantBadRef(t, err, cursor)
	}
	part := versiontable.Part{Versions: versions}
	shown, err := part.Show(ctx, acme, "customer", "d1")
	if err != nil || len(shown) != 3 || shown[0]["entry"] != ref("a").ID() {
		t.Errorf("the part %s showed %+v (%v)", part.Name(), shown, err)
	}
	if erased, err := part.Erase(ctx, acme, "customer", "d1"); err != nil || erased != 3 {
		t.Errorf("the part erased %d (%v)", erased, err)
	}
}

func wantBadRef(t *testing.T, err error, cursor string) {
	t.Helper()
	if !errors.Is(err, hooks.ErrBadRef) {
		t.Errorf("the cursor %q gave %v", cursor, err)
	}
}

// TestAVersionTheTableRefusesOrCannotReadBackIsAnError refuses a version of no known family and reads back a row
// whose evidence is not a list as an error, and pages one learned entry at a time.
func TestAVersionTheTableRefusesOrCannotReadBackIsAnError(t *testing.T) {
	ctx, s := context.Background(), embeddedStore(t)
	versions := versiontable.Of(s)
	cache := versionOf(hooks.EntryRef{Tenant: acme, Family: "cache", Set: "s", Entry: "e"}, 1)
	if err := versions.Record(ctx, cache); !errors.Is(err, versiontable.ErrStore) {
		t.Errorf("a version of no known family gave %v", err)
	}
	record(t, versions, versionOf(ref("a"), 1), versionOf(ref("b"), 1))
	first, next, err := versions.Learned(ctx, acme, policies, "", 1)
	rest, last, restErr := versions.Learned(ctx, acme, policies, next, 1)
	if got := entriesOf(first) + " | " + entriesOf(rest) + " | " + last; got != "a@1 | b@1 | " {
		t.Errorf("paging one at a time gave %s (%v %v)", got, err, restErr)
	}
	db, _, _ := s.TableParts()
	if _, err := db.ExecContext(ctx, `UPDATE entry_versions SET evidence = 'not a list'`); err != nil {
		t.Fatal(err)
	}
	if _, err := versions.List(ctx, ref("a"), 0); !errors.Is(err, versiontable.ErrStore) {
		t.Errorf("a row whose evidence is not a list gave %v", err)
	}
}

// TestAClosedStoreFailsEveryCallWithASentence carries the store's failure out of each call.
func TestAClosedStoreFailsEveryCallWithASentence(t *testing.T) {
	ctx, s := context.Background(), embeddedStore(t)
	versions := versiontable.Of(s)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	errs := []error{versions.Record(ctx, versionOf(ref("a"), 1))}
	_, err := versions.List(ctx, ref("a"), 0)
	errs = append(errs, err)
	_, _, err = versions.Get(ctx, ref("a"), 1)
	errs = append(errs, err)
	_, err = versions.EraseSubject(ctx, "acme", "customer", "d1")
	errs = append(errs, err)
	_, err = versiontable.Part{Versions: versions}.Show(ctx, "acme", "customer", "d1")
	errs = append(errs, err)
	_, err = versiontable.Part{Versions: versions}.EraseEntry(ctx, ref("a"))
	errs = append(errs, err)
	for _, err := range errs {
		if err == nil {
			t.Error("a call on a closed store passed")
		}
	}
}

// TestThePartForgetsEveryVersionOfOneEntryAndNoOther forgets each kept version of the corrected entry and keeps the
// versions of the subject's other entries.
func TestThePartForgetsEveryVersionOfOneEntryAndNoOther(t *testing.T) {
	ctx, versions := context.Background(), versiontable.Of(embeddedStore(t))
	record(t, versions, versionOf(ref("a"), 1), versionOf(ref("b"), 1), versionOf(ref("b"), 2))
	forgot, err := versiontable.Part{Versions: versions}.EraseEntry(ctx, ref("b"))
	if err != nil || forgot != 2 {
		t.Fatalf("the part forgot %d (%v)", forgot, err)
	}
	left, err := versions.List(ctx, ref("b"), 0)
	kept, keptErr := versions.List(ctx, ref("a"), 0)
	if err != nil || keptErr != nil || len(left) != 0 || len(kept) != 1 {
		t.Errorf("after forgetting b, b kept %d and a kept %d (%v %v)", len(left), len(kept), err, keptErr)
	}
}
