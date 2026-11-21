package consoletable_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/consoletable"

	_ "modernc.org/sqlite"
)

const digest = "console-digest-1"

func noon() time.Time {
	return time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
}

func rawTable(t *testing.T) *consoletable.Table {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, statement := range consoletable.Steps("INTEGER") {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return consoletable.New(consoletable.Dialect{DB: db, Q: func(q string) string { return q }})
}

// AC-2: the pending flow is taken once and an expired one is purged, never given.
func TestAC2TheConsolePendingFlowIsSingleUse(t *testing.T) {
	c := rawTable(t)
	live := store.ConsolePending{
		Digest: digest, Nonce: "n1", Verifier: "v1", Redirect: "/r", Back: "/b", ExpiresAt: noon().Add(time.Minute),
	}
	must(t, c.SaveConsolePending(live))
	must(t, c.SaveConsolePending(store.ConsolePending{Digest: "d0", Nonce: "n0", ExpiresAt: noon().Add(-time.Second)}))
	got, err := c.TakeConsolePending(digest, noon())
	if err != nil || got.Nonce != "n1" || got.Verifier != "v1" || got.Redirect != "/r" || got.Back != "/b" {
		t.Fatalf("the take gave %+v, %v", got, err)
	}
	if _, err := c.TakeConsolePending(digest, noon()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a replayed take gave %v", err)
	}
	if _, err := c.TakeConsolePending("d0", noon()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("an expired flow was not purged, got %v", err)
	}
}

// AC-14: a session renews within the absolute bound, the idle bound always wins, and an over-age one is never given.
func TestAC14TheConsoleSessionBoundsAreEnforced(t *testing.T) {
	c := rawTable(t)
	must(t, c.SaveConsoleSession(store.ConsoleSession{
		Digest: digest, Issuer: "shop", Subject: "sara", Environment: "prod", Company: "acme", AuthTime: noon(),
		IdleAt: noon().Add(time.Hour), AbsoluteAt: noon().Add(8 * time.Hour),
	}))
	got, err := c.RenewConsoleSession(digest, noon(), noon().Add(2*time.Hour))
	if err != nil || got.Subject != "sara" || !got.AuthTime.Equal(noon()) || !got.IdleAt.Equal(noon().Add(2*time.Hour)) {
		t.Fatalf("the renew gave %+v, %v", got, err)
	}
	capped, err := c.RenewConsoleSession(digest, noon().Add(time.Hour), noon().Add(20*time.Hour))
	if err != nil || !capped.IdleAt.Equal(noon().Add(8*time.Hour)) {
		t.Fatalf("the idle bound did not cap at the absolute bound: %+v, %v", capped, err)
	}
	if _, err := c.RenewConsoleSession(digest, noon().Add(9*time.Hour), noon().Add(10*time.Hour)); !errors.Is(
		err, store.ErrNotFound) {
		t.Fatalf("an over-age session was given, got %v", err)
	}
	must(t, c.DropConsoleSession(digest))
	if _, err := c.RenewConsoleSession(digest, noon(), noon().Add(time.Hour)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a dropped session was given, got %v", err)
	}
}

// AC-1: a nonce records its first use and refuses a replay, purging expired ones on the way.
func TestAC1TheConsoleNonceIsFirstUseOnly(t *testing.T) {
	c := rawTable(t)
	first, err := c.RecordConsoleNonce(digest, noon(), noon().Add(time.Hour))
	if err != nil || !first {
		t.Fatalf("the first use gave %v, %v", first, err)
	}
	again, err := c.RecordConsoleNonce(digest, noon(), noon().Add(time.Hour))
	if err != nil || again {
		t.Fatalf("a replayed nonce was taken, got %v, %v", again, err)
	}
	fresh, err := c.RecordConsoleNonce(digest, noon().Add(2*time.Hour), noon().Add(3*time.Hour))
	if err != nil || !fresh {
		t.Fatalf("an expired nonce was not purged, got %v, %v", fresh, err)
	}
}

// AC-8: every write and read on a store that cannot be reached fails closed, and the console tables step down freely.
func TestAC8AConsoleStoreThatCannotBeReachedFailsClosed(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "down.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range append(consoletable.Steps("INTEGER"), consoletable.Down()...) {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatalf("stepping the console tables up and down: %v", err)
		}
	}
	c := consoletable.New(consoletable.Dialect{DB: db, Q: func(q string) string { return q }})
	_ = db.Close()
	if err := c.SaveConsolePending(store.ConsolePending{Digest: digest}); err == nil {
		t.Error("a save on a closed store did not fail")
	}
	if err := c.SaveConsoleSession(store.ConsoleSession{Digest: digest}); err == nil {
		t.Error("a session save on a closed store did not fail")
	}
	if err := c.DropConsoleSession(digest); err == nil {
		t.Error("a drop on a closed store did not fail")
	}
	for name, err := range map[string]error{
		"take":  takeErr(c),
		"renew": renewErr(c),
		"nonce": nonceErr(c),
	} {
		if err == nil || errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s on a closed store gave %v", name, err)
		}
	}
}

func takeErr(c *consoletable.Table) error {
	_, err := c.TakeConsolePending(digest, noon())
	return err
}

func renewErr(c *consoletable.Table) error {
	_, err := c.RenewConsoleSession(digest, noon(), noon().Add(time.Hour))
	return err
}

func nonceErr(c *consoletable.Table) error {
	_, err := c.RecordConsoleNonce(digest, noon(), noon().Add(time.Hour))
	return err
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("the store refused: %v", err)
	}
}

func openAt(t *testing.T, path string, steps []string) (*sql.DB, *consoletable.Table) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, statement := range steps {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return db, consoletable.New(consoletable.Dialect{DB: db, Q: func(q string) string { return q }})
}

// @obligation AC-41
func TestEgretSessionAMRSurvivesRestartAndOldStoresMigrate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	steps := consoletable.Steps("INTEGER")
	db, old := openAt(t, path, steps[:len(steps)-1])
	if _, err := db.ExecContext(context.Background(), `INSERT INTO console_sessions
		(digest, issuer, subject, environment, company, auth_time, idle_at, absolute_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"kept-before", "shop", "sam", "prod", "acme", noon().UnixNano(), noon().Add(time.Hour).UnixNano(),
		noon().Add(8*time.Hour).UnixNano()); err != nil {
		t.Fatal(err)
	}
	before, err := old.RenewConsoleSession("kept-before", noon(), noon().Add(time.Hour))
	if err != nil || len(before.AMR) != 0 || before.Subject != "sam" {
		t.Fatalf("a session kept before amr reads %+v, %v", before, err)
	}
	must(t, old.SaveConsoleSession(store.ConsoleSession{
		Digest: digest, Issuer: "egret", Subject: "user-1", Environment: "prod", Company: "acme", AuthTime: noon(),
		AMR: []string{"webauthn", "uv"}, IdleAt: noon().Add(time.Hour), AbsoluteAt: noon().Add(8 * time.Hour),
	}))
	_ = db.Close()
	_, restarted := openAt(t, path, steps)
	got, err := restarted.RenewConsoleSession(digest, noon().Add(time.Minute), noon().Add(time.Hour))
	if err != nil || !got.AuthTime.Equal(noon()) || len(got.AMR) != 2 || got.AMR[0] != "webauthn" {
		t.Fatalf("after a restart the session reads %+v, %v", got, err)
	}
	must(t, restarted.DropConsoleSession(digest))
	if _, err := restarted.RenewConsoleSession(digest, noon(), noon().Add(time.Hour)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a dropped session was given, got %v", err)
	}
}

func TestAMRReadFailsClosed(t *testing.T) {
	db, c := openAt(t, filepath.Join(t.TempDir(), "amr.db"), consoletable.Steps("INTEGER"))
	must(t, c.SaveConsoleSession(store.ConsoleSession{
		Digest: digest, Issuer: "egret", Subject: "u", AuthTime: noon(), IdleAt: noon().Add(time.Hour),
		AbsoluteAt: noon().Add(8 * time.Hour),
	}))
	if _, err := db.ExecContext(context.Background(), `DROP TABLE console_session_amr`); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RenewConsoleSession(digest, noon(), noon().Add(time.Hour)); err == nil {
		t.Fatal("a missing amr table read as no method")
	}
	if err := c.DropConsoleSession(digest); err == nil {
		t.Fatal("a drop with a missing amr table passed")
	}
	if err := c.SaveConsoleSession(store.ConsoleSession{Digest: "x"}); err == nil {
		t.Fatal("a save with a missing amr table passed")
	}
}
