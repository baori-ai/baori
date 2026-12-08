package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
)

// fieldLicences is the field the stand-in takes and counts licences in.
const fieldLicences = "licences"

// @obligation AC-91
// TestAC91TheStandInTakesTheServerIdentityOnEnrolAndRefusesABadOne proves the stand-in accepts the enrol request's
// new server origin and name, shows them on its status, and refuses an identity that does not have the contract shape
// without spending the code.
func TestAC91TheStandInTakesTheServerIdentityOnEnrolAndRefusesABadOne(t *testing.T) {
	env, doc := standInEnv(t)
	stand, err := newStandIn(lookup(env), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	r := rig{stand: stand, doc: doc, server: httptest.NewTLSServer(stand.routes())}
	t.Cleanup(r.server.Close)
	code, _ := post(t, r.server, "/stand-in/codes", nil)[keyCode].(string)
	enrolment, _ := egret.NewEnrolmentWithKey(cryptojob.FromECDSA(newKey(t), ""), code, doc.Public())
	request, _ := enrolment.Request()
	request.ServerOrigin, request.ServerName = "https://guard.example.com/path", "prod-eu"
	if status, out := send(t, r.server, http.MethodPost, "/connector/enrol", request); status != http.StatusBadRequest ||
		out[keyCode] != "enrol-refused" {
		t.Fatalf("an origin with a path enrolled: %d %v", status, out)
	}
	request.ServerOrigin = "https://guard.example.com"
	if out := post(t, r.server, "/connector/enrol", request); out["document_fingerprint"] == "" {
		t.Fatalf("an enrol request with a good identity was refused: %v", out)
	}
	_, got := send(t, r.server, http.MethodGet, "/stand-in/status", nil)
	if got["server_origin"] != "https://guard.example.com" || got["server_name"] != "prod-eu" || got["enrolled"] != true {
		t.Fatalf("the status does not show the enrolled identity: %v", got)
	}
}

// @obligation AC-91
// TestAC91TheStandInServesLicencesOnEachSyncReplyExactlyAsSet proves the stand-in relays the licence envelopes the
// test sets on every sync reply, byte for byte, keeps the reply otherwise as the mode serves it, stops carrying them
// when the list is emptied, and refuses a list that is not envelope objects.
func TestAC91TheStandInServesLicencesOnEachSyncReplyExactlyAsSet(t *testing.T) {
	r := enrolled(t)
	kit := licencetest.New(t, licence.Momo)
	envelope := kit.Sign(t, kit.Licence(time.Now().Add(-time.Hour), licence.AccountOpen))
	if status, out := send(t, r.server, http.MethodPost, "/stand-in/licences",
		map[string]any{fieldLicences: []any{"not an envelope"}}); status != http.StatusBadRequest ||
		out[keyCode] != "bad-licences" {
		t.Fatalf("a licence that is not an object was taken: %d %v", status, out)
	}
	out := post(t, r.server, "/stand-in/licences", map[string]any{fieldLicences: []json.RawMessage{envelope}})
	if out[fieldLicences] != float64(1) {
		t.Fatalf("the licences were not set: %v", out)
	}
	post(t, r.server, "/stand-in/mode", map[string]string{"mode": modeGood})
	reply, _, err := r.conn.Sync(context.Background(), report())
	if err != nil || len(reply.Licences) != 1 || reply.Statement == "" {
		t.Fatalf("a sync reply carried %d licences and statement %t (%v)", len(reply.Licences), reply.Statement != "", err)
	}
	if strings.TrimSpace(reply.Licences[0]) != strings.TrimSpace(string(envelope)) {
		t.Fatalf("the licence was not relayed exactly: %s", reply.Licences[0])
	}
	post(t, r.server, "/stand-in/licences", map[string]any{fieldLicences: []json.RawMessage{}})
	if reply, _, err := r.conn.Sync(context.Background(), report()); err != nil || len(reply.Licences) != 0 {
		t.Fatalf("an emptied list still carried %d licences (%v)", len(reply.Licences), err)
	}
}
