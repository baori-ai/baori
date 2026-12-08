package egretsettings_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/auditfeed"
	"github.com/baori-ai/baori/runtime/internal/egret/egretsettings"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/schema"
)

// fakeDB is a settings database in memory: the lock is a mutex, and a migration that fails leaves no row.
type fakeDB struct {
	mu      sync.Mutex
	applied map[int]string
	order   []int
	failAt  int
}

func (f *fakeDB) Locked(_ context.Context, run func(egretsettings.Session) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return run(f)
}

func (f *fakeDB) Applied(context.Context) ([]egretsettings.Applied, error) {
	var out []egretsettings.Applied
	for version, sum := range f.applied {
		out = append(out, egretsettings.Applied{Version: version, Checksum: sum})
	}
	return out, nil
}

func (f *fakeDB) Apply(_ context.Context, m egretsettings.Migration) error {
	if m.Version == f.failAt {
		return errors.New("syntax error")
	}
	f.applied[m.Version], f.order = m.Checksum, append(f.order, m.Version)
	return nil
}

func anyOf(checks ...bool) bool { return slices.Contains(checks, true) }

func three() []egretsettings.Migration {
	return []egretsettings.Migration{{Version: 1, Checksum: "a"}, {Version: 2, Checksum: "b"}, {Version: 3, Checksum: "c"}}
}

// @obligation AC-21
// TestAC21TwoRunnersTogetherApplyEachMigrationOnceInVersionOrder runs two runners at once under the lock: each file
// applies once, in version order, and both report the highest version. The one bundled file is egret@d33f3503's.
func TestAC21TwoRunnersTogetherApplyEachMigrationOnceInVersionOrder(t *testing.T) {
	bundled := egretsettings.Bundled()
	if len(bundled) != 1 || bundled[0].Name != "0001_expand_settings_schema" ||
		bundled[0].Checksum != "f24e23b8fad3aaa130ec56a576502eda8af1e9fbbee603ce262b71296a97ab6e" {
		t.Fatalf("the bundled migrations are %+v", bundled)
	}
	db := &fakeDB{applied: map[int]string{}}
	results := make([]egretsettings.Result, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			result, err := egretsettings.Run(context.Background(), db, three())
			if err != nil {
				t.Errorf("runner %d: %v", i, err)
			}
			results[i] = result
		})
	}
	wg.Wait()
	applied := append(append([]int(nil), results[0].Applied...), results[1].Applied...)
	if !slices.Equal(db.order, []int{1, 2, 3}) || !slices.Equal(applied, []int{1, 2, 3}) ||
		results[0].Highest != 3 || results[1].Highest != 3 {
		t.Fatalf("applied %v, results %+v", db.order, results)
	}
}

// @obligation AC-21
// TestAC21AFailedMigrationStopsThereAndTheNextStartGoesOn applies nothing of a failed file, names its version, and a
// later start applies it and the rest, forward only.
func TestAC21AFailedMigrationStopsThereAndTheNextStartGoesOn(t *testing.T) {
	db := &fakeDB{applied: map[int]string{}, failAt: 2}
	if _, err := egretsettings.Run(context.Background(), db, three()); err == nil ||
		!strings.Contains(err.Error(), "migration 2") || !slices.Equal(db.order, []int{1}) {
		t.Fatalf("a failed file gave %v after %v", err, db.order)
	}
	db.failAt = 0
	result, err := egretsettings.Run(context.Background(), db, three())
	if err != nil || !slices.Equal(result.Applied, []int{2, 3}) || result.Highest != 3 || result.Ahead != nil {
		t.Fatalf("the next start gave %+v, %v", result, err)
	}
	if again, err := egretsettings.Run(context.Background(), db, three()); err != nil || len(again.Applied) != 0 {
		t.Fatalf("an up to date schema applied %v (%v)", again.Applied, err)
	}
}

// @obligation AC-35
// TestAC35AChecksumMismatchRefusesStartNamingTheVersion refuses when a stored file differs from the embedded one,
// naming the version; a schema newer than this connector is never downgraded and its stored version is reported.
func TestAC35AChecksumMismatchRefusesStartNamingTheVersion(t *testing.T) {
	db := &fakeDB{applied: map[int]string{1: "a", 2: "changed"}}
	_, err := egretsettings.Run(context.Background(), db, three())
	if !errors.Is(err, egretsettings.ErrChecksum) || !strings.Contains(fmt.Sprint(err), "migration 2") ||
		len(db.order) != 0 {
		t.Fatalf("a changed file gave %v and applied %v", err, db.order)
	}
	db = &fakeDB{applied: map[int]string{1: "a", 2: "b", 3: "c", 4: "d"}}
	result, err := egretsettings.Run(context.Background(), db, three())
	if err != nil || len(db.order) != 0 || result.Highest != 4 || !errors.Is(result.Ahead, schema.ErrAhead) {
		t.Fatalf("a newer schema gave %+v, %v, applied %v", result, err, db.order)
	}
}

// @obligation AC-20
// TestAC20AnUnsetSettingMeansNoSettingsDatabase opens nothing unset, so no version is reported; a bad value is
// refused naming the setting, never the value; the _FILE form is read; an unreachable database is an error.
func TestAC20AnUnsetSettingMeansNoSettingsDatabase(t *testing.T) {
	db, err := egretsettings.Open(func(string) string { return "" })
	result, migrateErr := db.Migrate(context.Background())
	_, headErr := db.Head(context.Background(), "c")
	if anyOf(db != nil, err != nil, migrateErr != nil, result.Highest != 0, db.Close() != nil,
		!errors.Is(db.Append(context.Background(), "c", 1, 1, nil), egretsettings.ErrNotSet), headErr == nil) {
		t.Fatalf("an unset setting gave %v, %v, %+v", db, err, result)
	}
	bad := "postgres://u:planted@%zz"
	_, err = egretsettings.Open(func(name string) string { return map[string]string{egretsettings.Setting: bad}[name] })
	if said := fmt.Sprint(err); anyOf(err == nil, !strings.Contains(said, egretsettings.Setting),
		strings.Contains(said, "planted")) {
		t.Fatalf("a bad address gave %v", err)
	}
	path := filepath.Join(t.TempDir(), "settings-url")
	_ = os.WriteFile(path, []byte("postgres://u:p@127.0.0.1:1/x?connect_timeout=1\n"), 0o600)
	filed, err := egretsettings.Open(func(name string) string {
		return map[string]string{egretsettings.Setting + "_FILE": path}[name]
	})
	if filed == nil || err != nil {
		t.Fatalf("the _FILE form gave %v, %v", filed, err)
	}
	_, migrateErr = filed.Migrate(context.Background())
	_, headErr = filed.Head(context.Background(), "c")
	appendErr := filed.Append(context.Background(), "c", 1, 1, nil)
	if anyOf(migrateErr == nil, headErr == nil, appendErr == nil, filed.Close() != nil) {
		t.Fatalf("an unreachable database gave %v, %v, %v", migrateErr, headErr, appendErr)
	}
}

// @obligation AC-36
// TestAC36NoCodePathDeletesOrTruncatesAuditRecords reads every source file of egretsettings and auditfeed: none
// deletes, truncates or drops, and the bundled schema keeps audit_chain append-only for update, delete and truncate.
func TestAC36NoCodePathDeletesOrTruncatesAuditRecords(t *testing.T) {
	removes := regexp.MustCompile(`(?i)\b(delete\s+from|truncate\s|drop\s+(table|schema)|\.Remove(All)?\()`)
	for _, dir := range []string{".", "../auditfeed"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, file := range files {
			text, _ := os.ReadFile(file) //nolint:gosec // the test reads this package's own sources
			if found := removes.Find(text); !strings.HasSuffix(file, "_test.go") && found != nil {
				t.Errorf("%s holds %q", file, found)
			}
		}
	}
	sql := egretsettings.Bundled()[0].SQL
	if !strings.Contains(sql, "before update or delete on egret_settings.audit_chain") ||
		!strings.Contains(sql, "before truncate on egret_settings.audit_chain") {
		t.Fatalf("the bundled schema does not keep audit_chain append-only")
	}
}

// settingsUser makes a database with a guard store schema and an egret_settings schema owned by a new login role.
func settingsUser(t *testing.T) (settings, admin, role string) {
	t.Helper()
	server := conformance.PostgresURL(t)
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	role = "egret_settings_" + hex.EncodeToString(random)
	run(t, server, `create database `+role, `create role `+role+` login password 'settings'`)
	t.Cleanup(func() {
		run(t, server, `drop database `+role+` with (force)`, `drop role `+role)
	})
	parsed, _ := url.Parse(server)
	parsed.Path = "/" + role
	admin = parsed.String()
	run(t, admin, `revoke all on database `+role+` from public`, `grant connect on database `+role+` to `+role,
		`create schema egret_settings authorization `+role, `create schema guard_store`,
		`create table guard_store.runs (id integer)`)
	parsed.User = url.UserPassword(role, "settings")
	return parsed.String(), admin, role
}

func run(t *testing.T, address string, statements ...string) {
	t.Helper()
	db, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("opening the server: %v", err)
	}
	defer func() { _ = db.Close() }()
	for _, statement := range statements {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

func open(t *testing.T, address string) *egretsettings.DB {
	t.Helper()
	db, err := egretsettings.Open(func(name string) string {
		return map[string]string{egretsettings.Setting: address}[name]
	})
	if err != nil {
		t.Fatalf("opening the settings database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// @obligation AC-21
// TestAC21PostgresRunnersTogetherApplyOnceAsTheSettingsUser starts two runners at once on Postgres: the file applies
// once, as the settings user, recorded in egret_settings.schema_versions with its applied time and checksum.
func TestAC21PostgresRunnersTogetherApplyOnceAsTheSettingsUser(t *testing.T) {
	settings, admin, role := settingsUser(t)
	results := make([]egretsettings.Result, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			var err error
			if results[i], err = open(t, settings).Migrate(context.Background()); err != nil {
				t.Errorf("runner %d: %v", i, err)
			}
		})
	}
	wg.Wait()
	if len(results[0].Applied)+len(results[1].Applied) != 1 || results[0].Highest != 1 || results[1].Highest != 1 {
		t.Fatalf("two runners gave %+v", results)
	}
	check, _ := sql.Open("pgx", admin)
	defer func() { _ = check.Close() }()
	var rows int
	var owner, sum string
	err := check.QueryRowContext(context.Background(), `select count(*), max(trim(checksum)),
		(select tableowner from pg_tables where schemaname = 'egret_settings' and tablename = 'audit_chain')
		from egret_settings.schema_versions where applied_at is not null`).Scan(&rows, &sum, &owner)
	if anyOf(err != nil, rows != 1, sum != egretsettings.Bundled()[0].Checksum, owner != role) {
		t.Fatalf("schema_versions holds %d rows, %q, owner %q (%v)", rows, sum, owner, err)
	}
	run(t, admin, `update egret_settings.schema_versions set checksum = repeat('0', 64)`)
	if _, err := open(t, settings).Migrate(context.Background()); !errors.Is(err, egretsettings.ErrChecksum) {
		t.Fatalf("a changed checksum gave %v", err)
	}
}

// @obligation AC-36
// TestAC36PostgresAuditRowsStayAndTheSettingsUserCannotReachTheGuardStore stores a batch through auditfeed, refuses
// a delete of it, and gives the settings user no right on the guard store's schema.
func TestAC36PostgresAuditRowsStayAndTheSettingsUserCannotReachTheGuardStore(t *testing.T) {
	settings, _, _ := settingsUser(t)
	db := open(t, settings)
	if _, err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	company := "01m89htrxp29v1q0swgp814fr5"
	e := egret.AuditEvent{
		ULID: "01m9bd4zr4n0xexzv89d5yhns6", Sequence: 1, RecordedAt: "2026-12-08T10:00:00.000000Z",
		Code: "agent.installed", ActorKind: "user", SubjectKind: "agent", SubjectID: "01m9bd4zr4n0xexzv89d5yhns8",
		Codes: []string{"a.b"}, PreviousHash: auditfeed.Genesis(company),
	}
	e.Hash = auditfeed.Hash(company, e)
	raw := `{"contract_version":"egret.audit.batch.v1","answer":"events","company":"` + company + `","events":[`
	encoded, _ := json.Marshal(e)
	feed := auditfeed.New(auditfeed.Options{Ledger: db})
	sign := func([]byte) ([]byte, error) { return []byte("s"), nil }
	feed.Take(context.Background(), []byte(raw+string(encoded)+`]}`), sign)
	feed.Take(context.Background(), []byte(raw+string(encoded)+`]}`), sign)
	head, err := db.Head(context.Background(), company)
	if err != nil || head.Sequence != 1 || head.Hash != e.Hash || feed.Confirmation().LastSequence != 1 {
		t.Fatalf("the head is %+v (%v), answer %+v", head, err, feed.Confirmation())
	}
	as, _ := sql.Open("pgx", settings)
	defer func() { _ = as.Close() }()
	for _, statement := range []string{
		`delete from egret_settings.audit_chain`, `truncate egret_settings.audit_chain`,
		`select * from guard_store.runs`,
	} {
		if _, err := as.ExecContext(context.Background(), statement); err == nil {
			t.Errorf("the settings user ran %s", statement)
		}
	}
}
