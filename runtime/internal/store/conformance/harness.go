// Package conformance is the store suite: every check any store.Store passes, memory, embedded and Postgres alike. A
// driver's conformance_test.go runs it with a harness; each numbered assertion is a named subtest.
package conformance

import (
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	// The driver that PostgresAddress opens the server with.
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// Harness makes the store under test. Reopen closes a store and opens the same one again; Crash drops a store without
// closing it, as a killed process would, and opens it again. Both are nil for a store that keeps nothing.
type Harness struct {
	Fresh  func(t *testing.T) store.Store
	Reopen func(t *testing.T, s store.Store) store.Store
	Crash  func(t *testing.T, s store.Store) store.Store
	// Second opens another handle on the same database beside s, as a second guard would. Nil uses s itself.
	Second func(t *testing.T, s store.Store) store.Store
}

// Store runs every check.
func Store(t *testing.T, h Harness) {
	t.Helper()
	storeAll(suite.Of(t), h)
}

func storeAll(t suite.T, h Harness) {
	t.Helper()
	kinds(t, h)
	pinned(t, h)
	races(t, h)
	replay(t, h)
	expiry(t, h)
	reopened(t, h)
	durability(t, h)
	shared(t, h)
	search(t, h)
	consoleSessions(t, h)
}

const (
	orderID     = "A-1"
	amountField = "amount"
	approvalID  = "ap_1"
	stepDone    = "done"
	opID        = "op_1"
	agentName   = "refund"
	sendPath    = "send"
	tenantA     = "tenant-a"
)

func noon() time.Time {
	return time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
}

func runOf(id string, at time.Time) store.Run {
	return store.Run{
		ID: id, Agent: agentName, Tenant: tenantA, ThreadID: "th_" + id, Mode: "fakes", Status: store.RunRunning,
		Input: map[string]any{amountField: 40.0, "order": orderID}, Plan: json.RawMessage(`{"agent":agentName}`),
		TraceID: "tr", RootSpan: "sp", Created: at, Actor: events.Actor{Kind: "user", Name: "ann"},
	}
}

func approvalOf(id, runID string) store.Approval {
	return store.Approval{
		ID: id, RunID: runID, Path: "approve", Approvers: []string{"a", "b"}, Count: 1, Status: store.ApprovalPending,
		Shows: map[string]any{amountField: 40.0}, Digest: "sha256:abc", OperationID: opID, Binds: agentName,
		Proposed: map[string]any{amountField: 40.0}, CanChange: []string{amountField},
	}
}

func answerOf(by string) store.Answer {
	return store.Answer{By: by, Unverified: true, Revision: 1, Decision: store.ApprovalApproved, At: noon()}
}

func fresh(t suite.T, h Harness) store.Store {
	t.Helper()
	s := h.Fresh(t.Testing())
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func withRun(t suite.T, s store.Store, id string) {
	t.Helper()
	must(t, s.CreateRun(runOf(id, noon())))
}

func must(t suite.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("the store refused: %v", err)
	}
}

func durable(t suite.T, h Harness) {
	t.Helper()
	if h.Reopen == nil {
		t.Skip("skipped: this store keeps nothing across a restart")
	}
}

// PostgresEnv names the server the Postgres store suite runs against.
const PostgresEnv = "BAORI_STORE_POSTGRES_URL"

// lastingVector puts the vector extension in the schema that outlives every test. A store turns the extension on in its
// own schema, and a test drops that schema with all that hangs on it: the vectors of every other test on the server.
// Packages share one server, so they take turns, and the lock is free again once the extension is there.
const lastingVector = `SELECT pg_advisory_xact_lock(7236518402);
	CREATE EXTENSION IF NOT EXISTS vector SCHEMA public`

// PostgresAddress gives the url of the server the env names, ready for stores in schemas of their own, or nothing when
// none is named. A server without the extension stays as it is, for the checks of a store that searches by words only.
func PostgresAddress(tb testing.TB) string {
	tb.Helper()
	address := os.Getenv(PostgresEnv)
	if address == "" {
		return ""
	}
	db, err := sql.Open("pgx", address)
	if err != nil {
		tb.Fatalf("opening the server: %v", err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(tb.Context(), lastingVector); err != nil {
		tb.Logf("the server has no lasting vector extension: %v", err)
	}
	return address
}

// PostgresURL gives the url of the server the env names, or reports the test skipped, never passed, when none is named:
// the opt-in pattern of the live model smoke test. The store-postgres CI job names one on every change.
func PostgresURL(t *testing.T) string {
	t.Helper()
	address := PostgresAddress(t)
	if address == "" {
		t.Skip("skipped: set " + PostgresEnv + " to a Postgres server url to run the Postgres store conformance suite")
	}
	return address
}

// SkipUnless skips a Postgres check whose server is not as the check needs, saying why.
func SkipUnless(tb testing.TB, ok bool, why string) {
	tb.Helper()
	if !ok {
		tb.Skip("skipped: " + why)
	}
}
