//go:build dockerproofs

package main

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/auditfeed"
	"github.com/baori-ai/baori/runtime/internal/egret/egretsettings"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// auditCompany is the company the stand-in delivers for.
const auditCompany = "01m89htrxp29v1q0swgp814fr5"

// settingsPostgres starts a throwaway Postgres container, makes the settings role and the schema egret_settings it
// owns, as the console makes them, beside a guard store schema, and gives the settings role's address. The container
// goes when the test ends. It waits for the container's own health check, pg_isready over TCP, which answers only once
// the real server listens, by reading Docker's healthy event from the moment before the run; nothing sleeps.
func settingsPostgres(t *testing.T) (settings, admin string) {
	t.Helper()
	since := strconv.FormatInt(time.Now().Unix()-1, 10)
	out, err := exec.CommandContext(context.Background(), "docker", "run", "-d", "--rm", "-e",
		"POSTGRES_PASSWORD=admin", "-p", "127.0.0.1::5432", "--health-cmd", "pg_isready -h 127.0.0.1 -U postgres",
		"--health-interval", "1s", "--health-retries", "60", "pgvector/pgvector:pg16").Output()
	if err != nil {
		t.Fatalf("starting Postgres: %v", err)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() {
		_ = exec.CommandContext(context.Background(), "docker", "rm", "-f", id).Run() //nolint:gosec // the container id
	})
	port, err := exec.CommandContext(context.Background(), "docker", "port", id, "5432").Output() //nolint:gosec // its id
	if err != nil {
		t.Fatalf("reading the Postgres port: %v", err)
	}
	host := strings.TrimSpace(strings.Split(string(port), "\n")[0])
	admin = "postgres://postgres:admin@" + host + "/postgres?sslmode=disable"
	healthy(t, id, since)
	db, _ := sql.Open("pgx", admin)
	defer func() { _ = db.Close() }()
	for _, statement := range []string{
		`create role egret_settings login password 'settings'`,
		`create schema egret_settings authorization egret_settings`,
		`create schema guard_store`, `create table guard_store.runs (id integer)`,
	} {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	return "postgres://egret_settings:settings@" + host + "/postgres?sslmode=disable", admin
}

// healthy blocks until Docker reports the container healthy, reading its events from since so an event before the
// read is not missed, and fails the test when none comes within waitWithin.
func healthy(t *testing.T, id, since string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitWithin)
	defer cancel()
	events := exec.CommandContext(ctx, "docker", "events", "--since", since, //nolint:gosec // the container's own id
		"--filter", "container="+id, "--filter", "event=health_status", "--format", "{{.Action}}")
	stdout, err := events.StdoutPipe()
	if err == nil {
		err = events.Start()
	}
	if err != nil {
		t.Fatalf("reading Docker's events: %v", err)
	}
	defer func() { _ = events.Process.Kill(); _ = events.Wait() }()
	lines := bufio.NewScanner(stdout)
	for lines.Scan() {
		if strings.TrimSpace(lines.Text()) == "health_status: healthy" {
			return
		}
	}
	t.Fatalf("Postgres was not healthy within %s", waitWithin)
}

// standInAudit is a stand-in Egret sync route: the first reply carries a two-event batch, every later one repeats it,
// and each report's audit block is kept.
type standInAudit struct {
	mu      sync.Mutex
	batch   json.RawMessage
	reports []map[string]json.RawMessage
}

func (s *standInAudit) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var envelope dsse.Envelope
	_ = json.Unmarshal(raw, &envelope)
	payload, _ := base64.StdEncoding.DecodeString(envelope.Payload)
	var body struct {
		Report map[string]json.RawMessage `json:"report"`
	}
	_ = json.Unmarshal(payload, &body)
	s.mu.Lock()
	s.reports = append(s.reports, body.Report)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"contract_version":"1","audit":%s}`, s.batch)
}

func twoEvents(t *testing.T) json.RawMessage {
	t.Helper()
	previous := auditfeed.Genesis(auditCompany)
	var events []egret.AuditEvent
	for seq := int64(1); seq <= 2; seq++ {
		e := egret.AuditEvent{
			ULID: fmt.Sprintf("01m9bd4zr4n0xexzv89d5y%04d", seq), Sequence: seq,
			RecordedAt: "2026-12-08T10:00:00.000000Z", Code: "agent.installed", ActorKind: "user",
			SubjectKind: "agent", SubjectID: "01m9bd4zr4n0xexzv89d5yhns8", PreviousHash: previous,
		}
		e.Hash = auditfeed.Hash(auditCompany, e)
		events, previous = append(events, e), e.Hash
	}
	first, last := int64(1), int64(2)
	raw, err := json.Marshal(egret.AuditBatch{
		ContractVersion: egret.AuditBatchVersion, Answer: "events", Company: auditCompany,
		FirstSequence: &first, LastSequence: &last, SettingsVersion: 1, Events: events,
	})
	if err != nil {
		t.Fatalf("building the batch: %v", err)
	}
	return raw
}

// deliveryRun migrates the settings database, wires the feed into a connector over the stand-in and syncs n times.
func deliveryRun(t *testing.T, settings, keeper string, egretURL string, client *http.Client,
	key cryptojob.PrivateKey, n int,
) (*auditfeed.Feed, egretsettings.Result) {
	t.Helper()
	db, err := egretsettings.Open(func(name string) string {
		return map[string]string{egretsettings.Setting: settings}[name]
	})
	if err != nil {
		t.Fatalf("opening the settings database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	result, err := db.Migrate(context.Background())
	if err != nil {
		t.Fatalf("migrating: %v", err)
	}
	feed := auditfeed.New(auditfeed.Options{
		Ledger: db, Keeper: auditfeed.File{Path: keeper},
		Company: auditCompany, SchemaVersion: result.Highest, Logf: t.Logf,
	})
	egretClient, err := egret.NewClient(egretURL, key, scheduler.SystemClock{}, client,
		func() string { return fmt.Sprint(time.Now().UnixNano()) })
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	conn := egret.NewConnector(egretClient, &egret.MemoryStore{}, scheduler.SystemClock{}, wakes.Inside{}, nil)
	conn.SetAudit(feed)
	for range n {
		report := egret.ObservedState{Environment: "p", Release: "r1", Health: egret.HealthOK, At: time.Now().Unix()}
		if _, _, err := conn.Sync(context.Background(), report); err != nil {
			t.Fatalf("a sync failed: %v", err)
		}
	}
	return feed, result
}

// @obligation AC-18
// @obligation AC-19
// @obligation AC-20
// @obligation AC-21
// @obligation AC-35
// @obligation AC-36
// TestAuditDeliveryIntoARealEgretSettingsDatabase runs the audit delivery against a real Postgres: the bundled
// migration applies as the settings user, the stand-in's batch is stored once though it comes three times, every
// report after it carries the same signed confirmation and the settings version, a restart migrates nothing and sends
// the same confirmation again, the stored rows cannot be deleted, and the settings user cannot read the guard store.
func TestAuditDeliveryIntoARealEgretSettingsDatabase(t *testing.T) {
	settings, admin := settingsPostgres(t)
	stand := &standInAudit{batch: twoEvents(t)}
	server := httptest.NewTLSServer(stand)
	defer server.Close()
	key, _, err := egret.NewServerKey()
	if err != nil {
		t.Fatalf("making the server key: %v", err)
	}
	keeper := filepath.Join(t.TempDir(), "audit-confirmation.json")
	feed, first := deliveryRun(t, settings, keeper, server.URL, server.Client(), key, 3)
	confirmation := feed.Confirmation()
	if len(first.Applied) != 1 || first.Highest != 1 || confirmation == nil || confirmation.LastSequence != 2 {
		t.Fatalf("the first run migrated %+v and answered %+v", first, confirmation)
	}
	signedAndRepeated(t, key, confirmation, stand.reports[1:])
	again, second := deliveryRun(t, settings, keeper, server.URL, server.Client(), key, 1)
	if len(second.Applied) != 0 || *again.Confirmation() != *confirmation {
		t.Fatalf("after a restart: migrated %+v, answered %+v", second, again.Confirmation())
	}
	auditRowsStay(t, settings, admin)
}

// signedAndRepeated checks the confirmation verifies under the server key and every report after the batch carries it
// with the settings version.
func signedAndRepeated(t *testing.T, key cryptojob.PrivateKey, confirmation *egret.AuditConfirmation,
	reports []map[string]json.RawMessage,
) {
	t.Helper()
	sig, _ := base64.RawURLEncoding.DecodeString(confirmation.Signature)
	if err := cryptojob.VerifyRequest(key.Public(), auditfeed.ConfirmationBytes(*confirmation),
		cryptojob.Signature{KeyID: key.ID(), Value: sig}); err != nil {
		t.Fatalf("the confirmation is not signed by the server key: %v", err)
	}
	for _, report := range reports {
		if !strings.Contains(string(report["audit_confirmation"]), confirmation.Signature) ||
			string(report["settings_schema_version"]) != "1" {
			t.Fatalf("a report carried %s and %s", report["audit_confirmation"], report["settings_schema_version"])
		}
	}
}

func auditRowsStay(t *testing.T, settings, admin string) {
	t.Helper()
	check, _ := sql.Open("pgx", admin)
	defer func() { _ = check.Close() }()
	var rows int
	if err := check.QueryRowContext(context.Background(),
		`select count(*) from egret_settings.audit_chain`).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("audit_chain holds %d rows (%v), want the two delivered once", rows, err)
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
