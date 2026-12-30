package keeptable_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/keeptable"
)

// person is who keeps or pulls a release in these tests.
const person = "sara"

func spoilt(t *testing.T, statements ...string) *keeptable.Table {
	t.Helper()
	held, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	db, _, q := held.TableParts()
	for _, statement := range statements {
		if _, err := db.ExecContext(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return keeptable.New(db, q)
}

func TestATableThatIsNotOursOrTakesNoChangeIsUnreachable(t *testing.T) {
	one := keeptable.Keep{Digest: "b", Who: person, At: time.Now()}
	other := spoilt(t, `CREATE TABLE kept_releases (name TEXT)`, `CREATE TABLE pulled_releases (name TEXT)`)
	if _, err := other.Load(t.Context()); !errors.Is(err, keeptable.ErrUnreachable) {
		t.Errorf("a list with no digests gave %v", err)
	}
	if _, err := other.Pulled(t.Context(), "a"); !errors.Is(err, keeptable.ErrUnreachable) {
		t.Errorf("a list of pulls with no digests gave %v", err)
	}
	empty := spoilt(t, `CREATE TABLE kept_releases (digest TEXT, who TEXT, at TEXT)`,
		`INSERT INTO kept_releases (digest) VALUES (NULL)`)
	if _, err := empty.Load(t.Context()); !errors.Is(err, keeptable.ErrUnreachable) {
		t.Errorf("a kept release with no digest gave %v", err)
	}
	stuck := spoilt(t, `CREATE TABLE kept_releases (digest TEXT PRIMARY KEY, who TEXT, at TEXT)`,
		`INSERT INTO kept_releases VALUES ('a', 'sara', '')`,
		`CREATE TRIGGER stay BEFORE DELETE ON kept_releases BEGIN SELECT RAISE(ABORT, 'no'); END`)
	if err := stuck.Keep(t.Context(), one, nil); !errors.Is(err, keeptable.ErrUnreachable) {
		t.Errorf("a release that cannot be dropped gave %v", err)
	}
}
