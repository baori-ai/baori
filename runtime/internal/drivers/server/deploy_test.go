package server_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/server"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
	_ "github.com/baori-ai/baori/runtime/internal/store/embedded"
)

type recordingMigrator struct {
	inner server.Migrator
	door  *order
}

func (m recordingMigrator) Migrate(ctx context.Context, env drivers.EnvironmentRef, digest string) error {
	m.door.add("migrate " + digest)
	return m.inner.Migrate(ctx, env, digest)
}

type failOn struct {
	digest string
	err    error
}

func (f failOn) Migrate(_ context.Context, _ drivers.EnvironmentRef, digest string) error {
	if digest == f.digest {
		return f.err
	}
	return nil
}

func runDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "run.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

const (
	firstTable = `CREATE TABLE runs_v1 (id TEXT PRIMARY KEY, status TEXT)`
	addedTable = `CREATE TABLE notes_v2 (id TEXT PRIMARY KEY, run TEXT)`
	addedCol   = `ALTER TABLE runs_v1 ADD COLUMN note TEXT`
)

// @obligation AC-60
func TestMigrateBeforeTrafficOlderImageReads(t *testing.T) {
	db := runDB(t)
	steps := map[string][][]string{
		drivertest.Digest(1): {{firstTable}},
		drivertest.Digest(2): {{firstTable}, {addedTable, addedCol}},
		drivertest.Digest(3): {{firstTable}, {addedTable, addedCol}, {`DROP TABLE runs_v1`}},
	}
	door := &order{}
	r := newRig(t, func(c *server.Config) {
		c.Door = door
		c.Migrate = recordingMigrator{door: door, inner: server.SQLMigrator{
			DB: db, Name: "run", Steps: func(digest string) ([][]string, error) { return steps[digest], nil },
		}}
	})
	env := drivertest.Attach(t, r.setup)
	ctx := t.Context()
	first := drivertest.Deploy(t, r.setup, env, 1)
	if _, err := db.ExecContext(ctx, `INSERT INTO runs_v1 (id, status) VALUES ('run-1', 'running')`); err != nil {
		t.Fatal(err)
	}
	r.pins.pin(first.Digest)
	drivertest.Deploy(t, r.setup, env, 2)
	want := []string{
		"migrate " + drivertest.Digest(1), "point " + drivertest.Digest(1),
		"migrate " + drivertest.Digest(2), "point " + drivertest.Digest(2),
	}
	if !slices.Equal(door.steps, want) {
		t.Errorf("the order was %v, want %v", door.steps, want)
	}
	var status string
	err := db.QueryRowContext(ctx, `SELECT status FROM runs_v1 WHERE id = 'run-1'`).Scan(&status)
	if err != nil || status != "running" {
		t.Errorf("the kept release 1 reads %q (%v) after the migration, want running", status, err)
	}
	_, err = r.driver.Deploy(ctx, env, r.setup.Trusted.Image(t, r.setup.Repository, drivertest.Digest(3)))
	if !errors.Is(err, server.ErrNotAdditive) || r.driver.Current(env) != drivertest.Digest(2) {
		t.Errorf("a dropping migration gave %v with the door on %s, want refused and release 2", err, r.driver.Current(env))
	}
}

func TestAdditive(t *testing.T) {
	cases := []struct {
		name      string
		statement string
		additive  bool
	}{
		{"a new table", addedTable, true},
		{"a new column", addedCol, true},
		{"a dropped table", "DROP TABLE runs", false},
		{"a renamed table", "ALTER TABLE runs RENAME TO old", false},
		{"a changed column", "ALTER TABLE runs ALTER COLUMN id TYPE int", false},
		{"deleted rows", "delete from runs", false},
	}
	for _, c := range cases {
		err := server.Additive([][]string{{c.statement}})
		if got := err == nil; got != c.additive {
			t.Errorf("%s: additive is %v (%v), want %v", c.name, got, err, c.additive)
		}
	}
	failing := errors.New("no steps")
	m := server.SQLMigrator{Steps: func(string) ([][]string, error) { return nil, failing }}
	if err := m.Migrate(t.Context(), drivers.EnvironmentRef{}, "d"); !errors.Is(err, failing) {
		t.Errorf("a step reader failure gave %v", err)
	}
}

func TestDeployFailuresChangeNothingVisible(t *testing.T) {
	ctx := context.Background()
	failing := errors.New("refused")
	cases := []struct {
		name    string
		breakIt func(r rig)
		want    error
	}{
		{"the engine does not start", func(r rig) { r.engine.failStart = failing }, failing},
		{"the front door does not move", func(r rig) { r.door.fail = failing }, failing},
		{"the migration fails", nil, failing},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, func(cfg *server.Config) {
				if c.breakIt == nil {
					cfg.Migrate = failOn{digest: drivertest.Digest(2), err: failing}
				}
			})
			env := drivertest.Attach(t, r.setup)
			drivertest.Deploy(t, r.setup, env, 1)
			if c.breakIt != nil {
				c.breakIt(r)
			}
			_, err := r.driver.Deploy(ctx, env, r.setup.Trusted.Image(t, r.setup.Repository, drivertest.Digest(2)))
			if !errors.Is(err, c.want) || r.driver.Current(env) != drivertest.Digest(1) {
				t.Errorf("got %v with the door on %s, want %v and release 1", err, r.driver.Current(env), c.want)
			}
		})
	}
}

func TestRerunRollbackAndKeeping(t *testing.T) {
	ctx := t.Context()
	r := newRig(t, nil)
	env := drivertest.Attach(t, r.setup)
	if _, err := r.driver.Rollback(ctx, env); !errors.Is(err, server.ErrNothingKept) {
		t.Errorf("a rollback with nothing kept gave %v", err)
	}
	drivertest.Deploy(t, r.setup, env, 1)
	calls := len(r.engine.seen())
	drivertest.Deploy(t, r.setup, env, 1)
	if len(r.engine.seen()) != calls {
		t.Errorf("a rerun of the same release changed the engine: %v", r.engine.seen())
	}
	r.pins.fail = errors.New("unreadable")
	second := drivertest.Deploy(t, r.setup, env, 2)
	warned := strings.Contains(r.logs.String(), "every earlier release is kept")
	if !slices.Contains(second.Kept, drivertest.Digest(1)) || !warned {
		t.Errorf("unreadable pins kept %v, want release 1 kept and a warning", second.Kept)
	}
	r.pins.fail = nil
	r.engine.failStop = errEngine
	third := drivertest.Deploy(t, r.setup, env, 3)
	if !slices.Contains(third.Kept, drivertest.Digest(2)) {
		t.Errorf("a release the engine would not stop was dropped: %v", third.Kept)
	}
	rollBackTwice(t, r, env)
}

func rollBackTwice(t *testing.T, r rig, env drivers.EnvironmentRef) {
	t.Helper()
	ctx := t.Context()
	r.engine.failStop = nil
	r.door.fail = errEngine
	if _, err := r.driver.Rollback(ctx, env); !errors.Is(err, errEngine) {
		t.Errorf("a front door that does not move on rollback gave %v", err)
	}
	r.door.fail = nil
	back, err := r.driver.Rollback(ctx, env)
	if err != nil {
		t.Fatal(err)
	}
	again := drivertest.Deploy(t, r.setup, env, 2)
	if back.Digest != drivertest.Digest(2) || again.Digest != back.Digest {
		t.Errorf("deploying the running release gave %s", again.Digest)
	}
}

func TestKeepAllStopsNothing(t *testing.T) {
	keeper := newRig(t, func(c *server.Config) { c.Pins = server.KeepAll{} })
	kenv := drivertest.Attach(t, keeper.setup)
	drivertest.Deploy(t, keeper.setup, kenv, 1)
	if kept := drivertest.Deploy(t, keeper.setup, kenv, 2).Kept; !slices.Contains(kept, drivertest.Digest(1)) {
		t.Errorf("KeepAll kept %v", kept)
	}
}

func TestDeployRefusesWithNoKeyOrEnvironment(t *testing.T) {
	trusted := drivertest.NewSigner(t)
	image := trusted.Image(t, "registry.test/a", drivertest.Digest(1))
	env := drivers.EnvironmentRef{ID: "none"}
	cases := []struct {
		name string
		cfg  server.Config
		want error
	}{
		{"an unknown environment", server.Config{Key: trusted.Public(), Engine: &engine{}}, server.ErrUnknownEnvironment},
		{"no trusted key", server.Config{Engine: &engine{}}, imagesig.ErrNoKey},
	}
	for _, c := range cases {
		if _, err := server.New(c.cfg).Deploy(t.Context(), env, image); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
}

func TestFileState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "deploy.json")
	r := newRig(t, func(c *server.Config) { c.State = server.File(path) })
	env := drivertest.Attach(t, r.setup)
	drivertest.Deploy(t, r.setup, env, 1)
	reread := newRig(t, func(c *server.Config) { c.State = server.File(path) })
	if got := reread.driver.Current(env); got != drivertest.Digest(1) {
		t.Errorf("a second driver on the same file reads %s", got)
	}
	broken := filepath.Join(t.TempDir(), "broken.json")
	if err := server.File(broken).Save(server.Snapshot{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(broken, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		state server.State
	}{
		{"not JSON", server.File(broken)},
		{"a folder", server.File(t.TempDir())},
	}
	for _, c := range cases {
		d := server.New(server.Config{State: c.state})
		if _, err := d.CreateLocation(t.Context(), drivers.Location{}); err == nil {
			t.Errorf("%s: the state was taken", c.name)
		}
		if _, err := d.Inventory(t.Context(), drivers.LocationRef{}); err == nil {
			t.Errorf("%s: the inventory read it", c.name)
		}
		if _, err := d.Health(t.Context(), env); err == nil {
			t.Errorf("%s: health read it", c.name)
		}
	}
	unwritable := server.File(filepath.Join(broken, "under-a-file", "deploy.json"))
	if err := unwritable.Save(server.Snapshot{}); err == nil {
		t.Errorf("a state under a file was written")
	}
}
