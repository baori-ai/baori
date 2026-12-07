package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/serverid"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
)

// How long the served connector is given to enrol and make its first sync: its first wait is at most five seconds.
const serveWithin = 30 * time.Second

// standIn is an in-process stand-in Egret over TLS: it keeps each enrol request and each sync call it is sent, and
// answers every sync with the reply set.
type standIn struct {
	mu     sync.Mutex
	enrols [][]byte
	syncs  [][]byte
	reply  string
	synced chan struct{}
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, egret.MaxBody))
	s.mu.Lock()
	defer s.mu.Unlock()
	switch r.URL.Path {
	case enrolPath:
		s.enrols = append(s.enrols, body)
		_, _ = w.Write([]byte(`{}`))
	case "/connector/sync":
		s.syncs = append(s.syncs, body)
		_, _ = w.Write([]byte(s.reply))
		if len(s.syncs) == 1 {
			close(s.synced)
		}
	default:
		http.NotFound(w, r)
	}
}

// lockedBuffer is a log the served connector writes from many goroutines.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// observedOf reads the observed state out of a sync call: the signed envelope's payload.
func observedOf(t *testing.T, call []byte) egret.ObservedState {
	t.Helper()
	var envelope dsse.Envelope
	if err := json.Unmarshal(call, &envelope); err != nil {
		t.Fatalf("the sync call is not an envelope: %v", err)
	}
	payload, err := base64.StdEncoding.DecodeString(envelope.Payload)
	if err != nil {
		t.Fatal(err)
	}
	var body egret.SyncBody
	if err := json.Unmarshal(payload, &body); err != nil {
		t.Fatalf("the sync body does not read: %v", err)
	}
	return body.Observed
}

// serveOnce runs the real connector command, egret.Serve over the real wiring, against the stand-in until its first
// sync is answered and done holds, then stops it with SIGTERM as a container stop would. The test holds SIGTERM
// itself all along, so the signal never stops the test binary.
//
//nolint:gocyclo // one bounded wait after another
func serveOnce(t *testing.T, s *standIn, values map[string]string, done func(log string) bool) string {
	t.Helper()
	held := make(chan os.Signal, 1)
	signal.Notify(held, syscall.SIGTERM)
	defer signal.Stop(held)
	log := &lockedBuffer{}
	stopped := make(chan int, 1)
	go func() { stopped <- runMain(nil, envFrom(values), log, egret.Serve) }()
	deadline := time.After(serveWithin)
	select {
	case <-s.synced:
	case code := <-stopped:
		t.Fatalf("the connector stopped with %d before its first sync: %s", code, log.String())
	case <-deadline:
		t.Fatalf("no sync within %s: %s", serveWithin, log.String())
	}
	for !done(log.String()) {
		select {
		case <-deadline:
			t.Fatalf("the sync reply was not taken within %s: %s", serveWithin, log.String())
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-stopped:
		if code != 0 {
			t.Fatalf("the connector stopped with %d: %s", code, log.String())
		}
	case <-time.After(serveWithin):
		t.Fatalf("the connector did not stop: %s", log.String())
	}
	return log.String()
}

// @obligation AC-90
// TestAC90TheServedConnectorEnrolsAndSyncsItsIdentityAndHandsRelayedLicencesToTheRenewer runs the connector command
// for real against a stand-in Egret: the enrol request and the observed state both carry server_origin and
// server_name, the same serverid the statement audience and the viewing link use; the sync reply relays one licence
// the store agent's Eliyce key signed and one another key signed, and only the Eliyce one reaches the licence folder.
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestAC90TheServedConnectorEnrolsAndSyncsItsIdentityAndHandsRelayedLicencesToTheRenewer(t *testing.T) {
	kit, other := licencetest.New(t, licence.Momo), licencetest.New(t, licence.Momo)
	now := time.Now()
	good := kit.Sign(t, kit.Licence(now, licence.AccountOpen))
	forged := other.Sign(t, other.Licence(now, licence.AccountOpen))
	reply, _ := json.Marshal(map[string]any{
		"interval_seconds": 3600, "contract_version": egret.ContractVersion,
		"licences": []json.RawMessage{forged, good},
	})
	s := &standIn{reply: string(reply), synced: make(chan struct{})}
	server := httptest.NewTLSServer(s)
	defer server.Close()
	folder := t.TempDir()
	values := connectorEnv(t, server, map[string]string{
		"BAORI_ENROL_CODE": "stand-in-code-1", "BAORI_ENVIRONMENT": stagingEnv, originSetting: serverOrigin,
		guardSetting: closedGuard, licence.LicenceDir: folder, licence.TestKeys: kit.KeysJSON(t),
		dirSetting: t.TempDir(),
	})
	log := serveOnce(t, s, values, func(log string) bool {
		_, err := os.Stat(filepath.Join(folder, licence.Momo+".json"))
		return err == nil && strings.Contains(log, "a licence Egret relayed was not taken")
	})
	want := serverid.Of(envFrom(values))
	if want.Origin != serverOrigin || want.Name != serverid.Name(envFrom(values)) || want.Name == "" {
		t.Fatalf("the server identity is %+v", want)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var enrol egret.EnrolRequest
	if len(s.enrols) != 1 || json.Unmarshal(s.enrols[0], &enrol) != nil || enrol.Valid() != nil ||
		enrol.ServerOrigin != want.Origin || enrol.ServerName != want.Name {
		t.Fatalf("the stand-in got the enrol requests %q", s.enrols)
	}
	observed := observedOf(t, s.syncs[0])
	if observed.ServerOrigin != want.Origin || observed.ServerName != want.Name {
		t.Fatalf("the observed state carried %q %q", observed.ServerOrigin, observed.ServerName)
	}
	held, err := os.ReadFile(filepath.Join(folder, licence.Momo+".json")) //nolint:gosec // the test's own folder
	if err != nil || !bytes.Equal(held, good) {
		t.Fatalf("the licence folder holds %q %v, want the Eliyce licence", held, err)
	}
	if !strings.Contains(log, "a licence Egret relayed was not taken") || strings.Contains(log, string(forged)) {
		t.Fatalf("the refused licence was not logged plainly: %s", log)
	}
}

// @obligation AC-90
// TestAC90TheLocationDriverAndTheOwnerMarkComeFromTheSettings proves the location gate's driver is the AWS driver
// only when BAORI_LOCATION_DRIVER names it, with the AWS names bound; an unknown driver stops the connector with a
// sentence naming the setting; and the owner mark is read only when the guard's approvers.json is set.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC90TheLocationDriverAndTheOwnerMarkComeFromTheSettings(t *testing.T) {
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, ctx: t.Context()}
	none, err := w.unblockOf(envFrom(nil), t.TempDir())
	if err != nil || none.driver != nil || none.owners != nil || none.applied == nil || none.places == nil ||
		none.licences == nil {
		t.Fatalf("no settings gave %+v %v", none, err)
	}
	set, err := w.unblockOf(envFrom(map[string]string{
		locationDriverSetting: awsdriver.Target, locationCompanySetting: "acme",
		approversSetting: filepath.Join(t.TempDir(), "approvers.json"),
	}), t.TempDir())
	if err != nil || set.driver == nil || set.company != "acme" || set.owners == nil {
		t.Fatalf("the AWS settings gave %+v %v", set, err)
	}
	if _, err := w.unblockOf(envFrom(map[string]string{locationDriverSetting: "gcp"}), t.TempDir()); err == nil ||
		!strings.Contains(err.Error(), locationDriverSetting) {
		t.Fatalf("an unknown driver gave %v", err)
	}
	place := drivers.LocationRef{ID: "123456789012:eu-west-1"}
	environment := drivers.EnvironmentRef{Location: place, ID: "baori-acme-staging-0123456789"}
	made, names := awsdriver.Names(place, environment), awsNames(place, environment)
	if len(made) == 0 || len(names) != len(made) {
		t.Fatalf("the AWS names are %v, bound as %v", made, names)
	}
	for i := range made {
		if names[i].Kind != made[i].Kind || names[i].Name != made[i].Name {
			t.Errorf("name %d is %+v, want %+v", i, names[i], made[i])
		}
	}
}
