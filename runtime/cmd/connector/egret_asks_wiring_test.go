package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/assume"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/auditfeed"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/egretsettings"
	"github.com/baori-ai/baori/runtime/internal/egret/location"
	"github.com/baori-ai/baori/runtime/internal/egret/observe"
)

// The customer's role and external id the wiring tests give through their _FILE form.
const (
	askedRoleARN    = "arn:aws:iam::123456789012:role/baori-location"
	askedExternalID = "customer-external-id-7"
	askedCompany    = "01j9zq4w8m5k3n2p6r7t8v9x0a"
	askedRefusal    = "audit-company"
	askedCode       = "stand-in-code-1"
	askedRelease    = "sha256:" + "ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12"
)

// heldLog is a log the wiring's sweeps may still write while a test reads it.
type heldLog struct {
	mu   sync.Mutex
	said bytes.Buffer
}

func (l *heldLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.said.Write(p)
}

func (l *heldLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.said.String()
}

// secretFile writes a secret into a file of the test's own and gives its path, for a setting's _FILE form.
func secretFile(t *testing.T, value string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(value+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// @obligation AC-29
// TestAC29TheServedConnectorReportsThroughTheAuditSinkItWasWiredWith runs the real connector command, egret.Serve over
// the real wiring: the audit answer kept in the connector's folder is in the first sync's observed state and report,
// so wire built the audit feed and serve handed it to the connector.
func TestAC29TheServedConnectorReportsThroughTheAuditSinkItWasWiredWith(t *testing.T) {
	reply, _ := json.Marshal(map[string]any{"interval_seconds": 3600, docContract: egret.ContractVersion})
	s := &standIn{reply: string(reply), synced: make(chan struct{})}
	server := httptest.NewTLSServer(s)
	defer server.Close()
	dir := t.TempDir()
	kept, _ := json.Marshal(egret.AuditConfirmation{
		ContractVersion: egret.AuditBatchVersion, Company: askedCompany, Refused: askedRefusal,
	})
	if err := os.WriteFile(filepath.Join(dir, auditfeed.KeptFile), kept, 0o600); err != nil {
		t.Fatal(err)
	}
	values := connectorEnv(t, server, map[string]string{
		keyEnrolCode: askedCode, keyEnvironment: stagingEnv, guardSetting: closedGuard,
		dirSetting: dir,
	})
	serveOnce(t, s, values, func(string) bool { return true })
	s.mu.Lock()
	defer s.mu.Unlock()
	observed := observedOf(t, s.syncs[0])
	if observed.AuditConfirmation == nil || observed.AuditConfirmation.Refused != askedRefusal ||
		observed.AuditConfirmation.Company != askedCompany {
		t.Fatalf("the first sync carried the audit answer %+v", observed.AuditConfirmation)
	}
}

// @obligation AC-29
// @obligation AC-21
// TestAC29TheSettingsMigrationsRunAsTheConnectorStarts proves wire builds the audit feed over egret_settings: unset,
// the feed is there with no settings version; set through its _FILE form to a database that cannot be reached, the
// migrations are tried as the connector starts, the start goes on with a feed that reports no settings version, and
// the log names the setting, never the address.
func TestAC29TheSettingsMigrationsRunAsTheConnectorStarts(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	w := wiring{ctx: t.Context(), clock: wireClock{}, log: &bytes.Buffer{}, listen: listenTCP}
	values := connectorEnv(t, server, map[string]string{dirSetting: t.TempDir(), guardSetting: closedGuard})
	parts, err := w.wire(egret.Settings{Env: envFrom(values), Store: &egret.MemoryStore{}, Environment: stagingEnv})
	feed, ok := parts.Audit.(*auditfeed.Feed)
	if err != nil || !ok || feed == nil || feed.SettingsSchemaVersion() != 0 {
		t.Fatalf("with no settings database wire gave %T %v", parts.Audit, err)
	}
	address := "postgres://settings@127.0.0.1:1/egret?connect_timeout=1&sslmode=disable"
	values = connectorEnv(t, server, map[string]string{
		dirSetting: t.TempDir(), guardSetting: closedGuard, egretsettings.Setting + "_FILE": secretFile(t, address),
	})
	log := &heldLog{}
	w = wiring{ctx: t.Context(), clock: wireClock{}, log: log, listen: listenTCP}
	parts, err = w.wire(egret.Settings{Env: envFrom(values), Store: &egret.MemoryStore{}, Environment: stagingEnv})
	feed, ok = parts.Audit.(*auditfeed.Feed)
	if err != nil || !ok || feed.SettingsSchemaVersion() != 0 || !strings.Contains(log.String(), egretsettings.Setting) ||
		strings.Contains(log.String(), "settings@") {
		t.Fatalf("an unreachable settings database gave %T %v and logged %s", parts.Audit, err, log.String())
	}
}

// @obligation AC-20
// TestAC20TheServedConnectorKeepsEgretsSleepNoticeAndReportsIt runs the real connector command: a kept sleep notice is
// in the first sync's observed state as asleep_at, and Egret's asleep answer on that sync goes through the sync path
// into the feed and is kept in the connector's folder with the confirmation.
func TestAC20TheServedConnectorKeepsEgretsSleepNoticeAndReportsIt(t *testing.T) {
	asleep, _ := json.Marshal(egret.AuditBatch{
		ContractVersion: egret.AuditBatchVersion, Answer: "asleep", Company: askedCompany, Events: []egret.AuditEvent{},
	})
	reply, _ := json.Marshal(egret.Reply{IntervalSeconds: 3600, ContractVersion: egret.ContractVersion, Audit: asleep})
	s := &standIn{reply: string(reply), synced: make(chan struct{})}
	server := httptest.NewTLSServer(s)
	defer server.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, auditfeed.KeptFile)
	if err := (auditfeed.File{Path: path}).Save(auditfeed.Kept{AuditConfirmation: &egret.AuditConfirmation{
		ContractVersion: egret.AuditBatchVersion, Company: askedCompany, Refused: askedRefusal,
	}, AsleepAt: 1795000200}); err != nil {
		t.Fatal(err)
	}
	values := connectorEnv(t, server, map[string]string{
		keyEnrolCode: askedCode, keyEnvironment: stagingEnv, guardSetting: closedGuard,
		dirSetting: dir,
	})
	serveOnce(t, s, values, func(string) bool { return true })
	s.mu.Lock()
	observed := observedOf(t, s.syncs[0])
	s.mu.Unlock()
	kept, err := (auditfeed.File{Path: path}).Load()
	if observed.AsleepAt != 1795000200 || err != nil || kept.AsleepAt != 1795000200 || kept.AuditConfirmation == nil {
		t.Fatalf("the first sync carried asleep_at %d; kept %+v (%v)", observed.AsleepAt, kept, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	s = &standIn{reply: string(reply), synced: make(chan struct{})}
	server.Config.Handler = s
	serveOnce(t, s, values, func(string) bool {
		kept, err := (auditfeed.File{Path: path}).Load()
		return err == nil && kept.AsleepAt != 0
	})
}

// stsAnswer is a local STS that keeps each AssumeRole form and grants fresh credentials.
type stsAnswer struct {
	mu    sync.Mutex
	forms []map[string]string
}

func (s *stsAnswer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	s.mu.Lock()
	form := map[string]string{}
	for key := range r.PostForm {
		form[key] = r.PostForm.Get(key)
	}
	s.forms = append(s.forms, form)
	s.mu.Unlock()
	_, _ = fmt.Fprint(w, `<AssumeRoleResponse><AssumeRoleResult><Credentials><AccessKeyId>ASIA1</AccessKeyId>`+
		`<SecretAccessKey>secret-1</SecretAccessKey><SessionToken>token-1</SessionToken>`+
		`<Expiration>2026-12-08T12:15:00Z</Expiration></Credentials></AssumeRoleResult></AssumeRoleResponse>`)
}

// @obligation AC-29
// TestAC29TheLocationGateAssumesTheCustomersRoleAndMountsTheDeployRoute proves the AWS location driver is built for
// each gate call over the role read through its _FILE form (one AssumeRole with the external id), a role not set
// refuses with location-role-missing, and the deploy route is served on the public mux the real wiring builds.
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestAC29TheLocationGateAssumesTheCustomersRoleAndMountsTheDeployRoute(t *testing.T) {
	sts := &stsAnswer{}
	server := httptest.NewServer(sts)
	defer server.Close()
	values := map[string]string{
		locationDriverSetting: awsdriver.Target, aws.EndpointKey: server.URL, call.KeyAccess: "AKIABASEKEY",
		call.KeySecret: "base-secret", assume.KeyRoleARN + "_FILE": secretFile(t, askedRoleARN),
		assume.KeyExternalID + "_FILE": secretFile(t, askedExternalID),
	}
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, ctx: t.Context()}
	on := servedParts(t)
	roads, err := w.roadOf(envFrom(values), t.TempDir(), on.chain)
	if err != nil || roads.roleOf == nil {
		t.Fatalf("the AWS settings gave no role driver: %v", err)
	}
	place := location.Place{Location: "acme-prod", Account: "123456789012", Region: placeRegion}
	driver, err := roads.roleOf(t.Context(), place)
	sts.mu.Lock()
	forms := sts.forms
	sts.mu.Unlock()
	if err != nil || driver == nil || len(forms) != 1 || forms[0]["RoleArn"] != askedRoleARN ||
		forms[0]["ExternalId"] != askedExternalID || forms[0]["DurationSeconds"] != "900" {
		t.Fatalf("the gate call gave %v %v after the STS forms %v", driver, err, forms)
	}
	delete(values, assume.KeyRoleARN+"_FILE")
	delete(values, assume.KeyExternalID+"_FILE")
	bare, err := w.roadOf(envFrom(values), t.TempDir(), on.chain)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bare.roleOf(t.Context(), place); !errors.Is(err, assume.ErrMissing) {
		t.Fatalf("no role gave %v", err)
	}
	on.road = roads
	mux := w.publicMux(on)
	if !served(mux, chain.LocationDeployPattern) {
		t.Fatal("the deploy route is not served")
	}
	answer := httptest.NewRecorder()
	mux.ServeHTTP(answer, httptest.NewRequestWithContext(t.Context(), http.MethodPut,
		"/_baori/v1/locations/acme-prod/environments/"+stagingEnv+"/desired", strings.NewReader("{}")))
	if answer.Code == http.StatusNotFound || answer.Code < 400 || !strings.Contains(answer.Body.String(), `"code"`) {
		t.Fatalf("the deploy route answered %d %s", answer.Code, answer.Body.String())
	}
}

// @obligation AC-29
// TestAC29TheObserverListsTheRefusedReleasesAndTheGuardsApprovals proves the observed state wire builds carries the
// approvals the guard asked, by role code alone, and that the apply pipeline records refused releases in the one list
// the observer reads and the location gate's deploy route writes.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC29TheObserverListsTheRefusedReleasesAndTheGuardsApprovals(t *testing.T) {
	guard := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/approvals":
			_, _ = fmt.Fprint(w, `{"approvals":[{"id":"a1","agent":"refunds","risk":"high",`+
				`"approvers":["finance-lead","Maya Smith"],"due_at":"2026-12-09T00:00:00Z","status":"pending"}]}`)
		case "/api/runs":
			_, _ = fmt.Fprint(w, `{"runs":[]}`)
		default:
			_, _ = fmt.Fprint(w, `{"codes":[]}`)
		}
	}))
	defer guard.Close()
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	w := wiring{ctx: t.Context(), clock: wireClock{}, log: &bytes.Buffer{}, listen: listenTCP}
	values := connectorEnv(t, server, map[string]string{dirSetting: t.TempDir(), guardSetting: guard.URL})
	parts, err := w.wire(egret.Settings{Env: envFrom(values), Store: &egret.MemoryStore{}, Environment: stagingEnv})
	if err != nil {
		t.Fatal(err)
	}
	observed := parts.Observe(t.Context(), egret.ObservedState{Health: egret.HealthOK}, time.Time{})
	if len(observed.Approvals) != 1 || strings.Join(observed.Approvals[0].AskedRoles, ",") != "finance-lead" {
		t.Fatalf("the observed approvals are %+v", observed.Approvals)
	}
	on := servedParts(t)
	recording, ok := on.pipe.Record.(observe.Recording)
	if !ok || recording.Releases != on.road.releases {
		t.Fatalf("the pipeline records into %T, not the road's release list", on.pipe.Record)
	}
	var recorder apply.ReleaseRecorder = recording
	recorder.RefusedRelease(stagingEnv, askedRelease, "signer-not-trusted")
	observer := w.observer(on.settings, recording.Refusals, on.chain, on.road, on.road.sourcesOf(on.settings.Env,
		on.chain, on.pipe))
	listed := observer.Observe(t.Context(), egret.ObservedState{Health: egret.HealthOK}, time.Time{}).RefusedReleases
	if len(listed) != 1 || listed[0].Release != askedRelease || listed[0].Code != "signer-not-trusted" {
		t.Fatalf("the observed refused releases are %+v", listed)
	}
}

func TestHeldLogIsReadWhileASweepWritesIt(t *testing.T) {
	t.Run("AC-87: the log a sweep writes and a test reads shares one lock", func(t *testing.T) {
		log := &heldLog{}
		var sweep sync.WaitGroup
		sweep.Go(func() {
			for range 100 {
				if _, err := log.Write([]byte("s")); err != nil {
					t.Error(err)
				}
			}
		})
		for range 100 {
			_ = log.String()
		}
		sweep.Wait()
		if got := len(log.String()); got != 100 {
			t.Fatalf("the log holds %d writes, not 100", got)
		}
	})
}
