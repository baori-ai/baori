package picture_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"log/slog"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/braintest"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/picturetable"
)

const (
	tenant      = "acme"
	stripe      = "stripe"
	hubspot     = "hubspot"
	finance     = "finance"
	keyMail     = "email"
	keyCustomer = "customer"
)

func memoryKey() []byte {
	return bytes.Repeat([]byte{7}, 32)
}

type world struct {
	table   *picturetable.Table
	picture brain.Picture
	keys    *picture.Keyring
	vault   *picture.MemoryVault
	db      *sql.DB
	desk    *frontdesk.Inside
	clock   *clock
	logs    *bytes.Buffer
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = at
}

func noon() time.Time {
	return time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
}

func newWorld(t *testing.T) *world {
	t.Helper()
	s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	db, tx, q := s.TableParts()
	c := &clock{now: noon()}
	var n int
	ids := func() string { n++; return "id-" + strconv.Itoa(n) }
	settings := braintest.Settings()
	table := picturetable.New(picturetable.Dialect{DB: db, Tx: tx, Q: q}, settings, c.Now, ids)
	sealer, err := memory.NewSealer(memoryKey(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	vault := &picture.MemoryVault{}
	keys := picture.NewKeyring(sealer, vault, rand.Reader)
	return &world{
		table: table, picture: picture.Sealed{Picture: table, Keys: keys, Settings: settings}, keys: keys, vault: vault,
		db: db, desk: frontdesk.NewInside(c.Now), clock: c, logs: &bytes.Buffer{},
	}
}

func (w *world) intake() picture.Intake {
	return picture.Intake{
		Picture: w.picture, Desk: w.desk, Now: w.clock.Now, Log: slog.New(slog.NewTextHandler(w.logs, nil)),
	}
}

func signup(tool, source string, at time.Time, keys ...brain.Key) brain.Happening {
	return brain.Happening{
		Tool: tool, SourceID: source, At: at, FromKind: brain.FromTool, FromName: tool, What: "signed-up",
		Handler: "intake", Touches: []brain.Touch{{Kind: "signup", Keys: keys}},
	}
}

func key(tool, name, value string) brain.Key {
	return brain.Key{Tool: tool, Name: name, Value: value}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func filed(t *testing.T, w *world, h brain.Happening) brain.Filed {
	t.Helper()
	f, err := w.picture.File(context.Background(), tenant, h)
	must(t, err)
	return f
}

func rows(t *testing.T, w *world, query string, args ...any) []string {
	t.Helper()
	found, err := w.db.QueryContext(context.Background(), query, args...)
	must(t, err)
	defer func() { _ = found.Close() }()
	values := []string{}
	for found.Next() {
		var value string
		must(t, found.Scan(&value))
		values = append(values, value)
	}
	must(t, found.Err())
	return values
}

func newSettings() brain.Settings {
	return braintest.Settings()
}
