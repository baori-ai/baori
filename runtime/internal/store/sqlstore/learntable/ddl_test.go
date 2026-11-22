package learntable_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

// opened is one store under test at the newest version, with the raw handle the checks read the catalogue through.
type opened struct {
	store   *sqlstore.Store
	db      *sql.DB
	objects string
	reopen  func(t *testing.T) opened
	closer  func()
}

const sqliteObjects = `SELECT type || ':' || name FROM sqlite_master WHERE type IN ('table', 'index')
	AND name NOT LIKE 'sqlite_%' UNION ALL SELECT 'column:runs.' || name FROM pragma_table_info('runs')
	UNION ALL SELECT 'column:knowledge_documents.' || name FROM pragma_table_info('knowledge_documents')`

const postgresObjects = `SELECT 'table:' || tablename FROM pg_tables WHERE schemaname = current_schema()
	UNION ALL SELECT 'index:' || indexname FROM pg_indexes WHERE schemaname = current_schema()
	UNION ALL SELECT 'column:' || table_name || '.' || column_name FROM information_schema.columns
	WHERE table_schema = current_schema() AND table_name IN ('runs', 'knowledge_documents')`

func embeddedAt(t *testing.T, path string) opened {
	t.Helper()
	s, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("opening the embedded store: %v", err)
	}
	db, _, _ := s.TableParts()
	return opened{
		store: s.Store, db: db, objects: sqliteObjects, closer: func() { _ = s.Close() },
		reopen: func(t *testing.T) opened { t.Helper(); _ = s.Close(); return embeddedAt(t, path) },
	}
}

func freshEmbedded(t *testing.T) opened {
	t.Helper()
	return embeddedAt(t, filepath.Join(t.TempDir(), "baori.db"))
}

func postgresAt(t *testing.T, address string) opened {
	t.Helper()
	s, err := postgres.Open(context.Background(), "store", address, postgres.DefaultPool())
	if err != nil {
		t.Fatalf("opening the Postgres store: %v", err)
	}
	db, _, _ := s.TableParts()
	return opened{
		store: s.Store, db: db, objects: postgresObjects, closer: func() { _ = s.Close() },
		reopen: func(t *testing.T) opened { t.Helper(); _ = s.Close(); return postgresAt(t, address) },
	}
}

func freshPostgres(t *testing.T) opened {
	t.Helper()
	address := conformance.PostgresURL(t)
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	name := "baori_v14_" + hex.EncodeToString(random)
	admin, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("opening the server: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.ExecContext(context.Background(), `DROP SCHEMA `+name+` CASCADE`)
		_ = admin.Close()
	})
	if _, err := admin.ExecContext(context.Background(), `CREATE SCHEMA `+name); err != nil {
		t.Fatalf("creating a schema: %v", err)
	}
	parsed, _ := url.Parse(address)
	query := parsed.Query()
	query.Set("search_path", name)
	parsed.RawQuery = query.Encode()
	return postgresAt(t, parsed.String())
}

func bothStores(t *testing.T, check func(t *testing.T, fresh func(t *testing.T) opened)) {
	t.Helper()
	t.Run("embedded", func(t *testing.T) { check(t, freshEmbedded) })
	t.Run("postgres", func(t *testing.T) { check(t, freshPostgres) })
}

func catalogue(t *testing.T, o opened) []string {
	t.Helper()
	rows, err := o.db.QueryContext(context.Background(), o.objects)
	if err != nil {
		t.Fatalf("reading the catalogue: %v", err)
	}
	defer func() { _ = rows.Close() }()
	found := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		found = append(found, name)
	}
	slices.Sort(found)
	return found
}

func version14Objects() []string {
	wanted := []string{"column:runs.tenant"}
	for _, column := range []string{"origin", "state", "lesson", "approved_by", "evidence", "entry_version"} {
		wanted = append(wanted, "column:knowledge_documents."+column)
	}
	for _, table := range learntable.Version14Tables() {
		wanted = append(wanted, "table:"+table)
	}
	for _, index := range []string{
		"entry_versions_subject", "learning_lessons_agent", "learning_lessons_open", "brain_things_stuck",
		"brain_keys_value", "brain_happenings_at",
	} {
		wanted = append(wanted, "index:"+index)
	}
	return wanted
}

func exec(t *testing.T, o opened, statement string) error {
	t.Helper()
	_, err := o.db.ExecContext(context.Background(), statement)
	return err
}

func versionOf(t *testing.T, o opened) int {
	t.Helper()
	found, err := o.store.Version(context.Background())
	if err != nil {
		t.Fatalf("reading the version: %v", err)
	}
	return found
}

// @obligation AC-1
// TestVersion14MigratesBothStoresAndReruns opens an empty embedded store and an empty Postgres store, finds every
// version 14 table, index and column, then opens each again, and again from version 13 over the same tables, and
// finds nothing changed.
func TestVersion14MigratesBothStoresAndReruns(t *testing.T) {
	bothStores(t, migratesAndReruns)
}

func migratesAndReruns(t *testing.T, fresh func(t *testing.T) opened) {
	t.Helper()
	o := fresh(t)
	if versionOf(t, o) != 14 || o.store.Current() != 14 {
		t.Fatalf("an empty store reached version %d of %d, want 14", versionOf(t, o), o.store.Current())
	}
	before := catalogue(t, o)
	missing(t, before, "version 14 did not make")
	again := o.reopen(t)
	sameSchema(t, before, again, "opening again")
	if err := exec(t, again, `UPDATE baori_schema SET version = 13`); err != nil {
		t.Fatal(err)
	}
	rerun := again.reopen(t)
	defer rerun.closer()
	sameSchema(t, before, rerun, "running version 14 again over its own tables")
	defaultsAndOpenLessons(t, rerun)
}

// missing names each version 14 object a catalogue lacks.
func missing(t *testing.T, found []string, said string) {
	t.Helper()
	for _, object := range version14Objects() {
		if !slices.Contains(found, object) {
			t.Errorf("%s %s", said, object)
		}
	}
}

// sameSchema stops when a store's catalogue or version moved from what it was.
func sameSchema(t *testing.T, before []string, o opened, what string) {
	t.Helper()
	if after := catalogue(t, o); !slices.Equal(before, after) || versionOf(t, o) != 14 {
		t.Fatalf("%s changed the schema:\n%v\n%v", what, before, after)
	}
}

func defaultsAndOpenLessons(t *testing.T, o opened) {
	t.Helper()
	for _, statement := range []string{
		`INSERT INTO runs (id, status, created, doc, plan) VALUES ('run-1', 'done', 1, '{}', '{}')`,
		`INSERT INTO knowledge_documents (tenant, kset, source, document, version, kind, digest)
			VALUES ('t', 's', 'src', 'd', '1', '', '')`,
		lessonRow("L1", "proposed"), lessonRow("L2", "refused"),
	} {
		if err := exec(t, o, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	if err := exec(t, o, lessonRow("L3", "waiting")); err == nil {
		t.Error("a second open lesson of one fingerprint was kept beside the first")
	}
	var tenant string
	var state sql.NullString
	err := o.db.QueryRowContext(context.Background(), `SELECT r.tenant, d.state FROM runs r, knowledge_documents d
		WHERE r.id = 'run-1'`).Scan(&tenant, &state)
	if err != nil || tenant != "default" || state.Valid {
		t.Errorf("a run without a tenant read %q and a document kept before version 14 read state %v (%v)",
			tenant, state, err)
	}
}

func lessonRow(id, state string) string {
	return `INSERT INTO learning_lessons (tenant, id, agent, agent_version, kind, path, text, target, evidence,
		expects, confidence, fingerprint, state, created, updated) VALUES ('t', '` + id + `', 'refund', '1',
		'knowledge', 'data', 'x', 'y', '{}', 'works', 0.5, 'f', '` + state + `', 1, 1)`
}

// oneRowEach is one row for every version 14 table, and a learned knowledge document.
func oneRowEach() map[string]string {
	return map[string]string{
		"entry_versions": `INSERT INTO entry_versions (tenant, family, set_name, entry, version, body, origin, state,
			at) VALUES ('t', 'memory', 's', 'e', 1, '{}', 'run', 'approved', 1)`,
		"learning_lessons": lessonRow("L1", "proposed"),
		"learning_refused": `INSERT INTO learning_refused VALUES ('t', 'f', 'L1', 'a', 'r', 1)`,
		"learning_cases": `INSERT INTO learning_cases (tenant, agent, run, sort, input, answers, output, at)
			VALUES ('t', 'a', 'r', 'kept', '{}', '[]', '{}', 1)`,
		"learning_tickets": `INSERT INTO learning_tickets (tenant, lesson, connection, state, attempts, at)
			VALUES ('t', 'L1', 'jira', 'pending', 0, 1)`,
		"learning_switches": `INSERT INTO learning_switches VALUES ('t', '*', 1, 'owner', 1)`,
		"learning_numbers":  `INSERT INTO learning_numbers VALUES ('t', 'a', '2026-W47', 1, 1, 1, 1, '{}', 0)`,
		"learning_cursors":  `INSERT INTO learning_cursors VALUES ('t', 'a', 'c', 1)`,
		"learning_teach":    `INSERT INTO learning_teach VALUES ('t', 'T1', 'a', 'r', 'c', 'p', 1, 0)`,
		"brain_things": `INSERT INTO brain_things VALUES ('t', 'B1', 'customers', 'signup', 'new', 'nobody', '', 1,
			'', '', 'internal', 1)`,
		"brain_keys":  `INSERT INTO brain_keys VALUES ('t', 'stripe', 'email', 'd', 1, 'B1')`,
		"brain_links": `INSERT INTO brain_links VALUES ('t', 'B1', 'B2', 'same-as', 1, 1)`,
		"brain_happenings": `INSERT INTO brain_happenings (tenant, id, tool, source_id, at, from_kind, from_name,
			what, filed, ord) VALUES ('t', 'H1', 'stripe', 's1', 1, 'tool', 'stripe', 'signup', 1, 1)`,
		"brain_touches": `INSERT INTO brain_touches VALUES ('t', 'H1', 'B1')`,
		"brain_waiting": `INSERT INTO brain_waiting (tenant, tool, source_id, body, queued, attempts, parked)
			VALUES ('t', 'stripe', 's1', '{}', 1, 0, 0)`,
		"brain_unhandled": `INSERT INTO brain_unhandled VALUES ('t', 'signup', 'x', 1, 1)`,
		"brain_flags":     `INSERT INTO brain_flags (tenant, thing, reason, since_at, at) VALUES ('t', 'B1', 'stuck', 1, 1)`,
		"knowledge_documents": `INSERT INTO knowledge_documents (tenant, kset, source, document, version, kind,
			digest, origin, state) VALUES ('t', 's', 'src', 'd', '1', '', '', 'learned', 'waiting')`,
	}
}

// @obligation AC-2
// TestVersion14StepDownRefusesWhileRowsExist puts one row in each version 14 table in turn and finds the step down
// refused with the version 14 sentence and nothing dropped, then steps an empty version 14 down and finds every
// version 14 table, index and column gone, and the store migrates forward again.
func TestVersion14StepDownRefusesWhileRowsExist(t *testing.T) {
	bothStores(t, stepsDown)
}

func stepsDown(t *testing.T, fresh func(t *testing.T) opened) {
	t.Helper()
	o := fresh(t)
	defer o.closer()
	before := catalogue(t, o)
	for table, row := range oneRowEach() {
		refusedWith(t, o, before, table, row)
	}
	if err := o.store.StepDown(context.Background()); err != nil {
		t.Fatalf("an empty version 14 was not stepped down: %v", err)
	}
	after := catalogue(t, o)
	for _, object := range version14Objects() {
		if slices.Contains(after, object) {
			t.Errorf("the step down left %s", object)
		}
	}
	if versionOf(t, o) != 13 {
		t.Errorf("the step down left version %d, want 13", versionOf(t, o))
	}
	forward := o.reopen(t)
	defer forward.closer()
	if !slices.Equal(before, catalogue(t, forward)) {
		t.Error("migrating forward again did not bring version 14 back as it was")
	}
}

// refusedWith puts one row in a table, finds the step down refused with nothing dropped, and takes the row out.
func refusedWith(t *testing.T, o opened, before []string, table, row string) {
	t.Helper()
	if err := exec(t, o, row); err != nil {
		t.Fatalf("%s: %v", table, err)
	}
	err := o.store.StepDown(context.Background())
	if !errors.Is(err, learntable.ErrHoldsLearning) || !strings.Contains(err.Error(),
		"version 14 holds learned entries, lessons, tickets or happenings; nothing was dropped") {
		t.Errorf("a row in %s gave %v, want the version 14 sentence", table, err)
	}
	if versionOf(t, o) != 14 || !slices.Equal(before, catalogue(t, o)) {
		t.Errorf("a refused step down with a row in %s dropped something", table)
	}
	if err := exec(t, o, `DELETE FROM `+table); err != nil {
		t.Fatal(err)
	}
}
