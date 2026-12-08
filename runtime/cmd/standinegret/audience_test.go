package main

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/serverid"
)

// keyDocumentFingerprint is the field the stand-in answers an enrol request with and takes a confirmation by.
const keyDocumentFingerprint = "document_fingerprint"

// enrolAs enrols one connector key with the stand-in, carrying the server origin and name serverid gives for the
// connector's settings as the connector's enrol request does, and confirms both fingerprints.
func enrolAs(t *testing.T, connector map[string]string) (*standIn, *ecdsa.PrivateKey, *ecdsa.PrivateKey) {
	t.Helper()
	env, doc := standInEnv(t)
	stand, err := newStandIn(lookup(env), time.Now)
	if err != nil {
		t.Fatalf("building the stand-in: %v", err)
	}
	server := httptest.NewTLSServer(stand.routes())
	t.Cleanup(server.Close)
	key := newKey(t)
	code, _ := post(t, server, "/stand-in/codes", nil)[keyCode].(string)
	enrolment, _ := egret.NewEnrolmentWithKey(cryptojob.FromECDSA(key, ""), code, doc.Public())
	request, _ := enrolment.Request()
	identity := serverid.Of(lookup(connector))
	request.ServerOrigin, request.ServerName = identity.Origin, identity.Name
	if out := post(t, server, "/connector/enrol", request); out[keyDocumentFingerprint] == "" {
		t.Fatalf("the enrol request was refused: %v", out)
	}
	serverFP, documentFP := enrolment.Fingerprints()
	confirm := struct {
		Server   string `json:"server_fingerprint"`
		Document string `json:"document_fingerprint"`
	}{serverFP, documentFP}
	post(t, server, "/stand-in/confirm", confirm)
	return stand, key, doc
}

// connectorTakes runs a reply the stand-in serves through the connector's apply pipeline with the audience the
// connector wiring gives it: this server's name from serverid.Name, the project of the policy in force, and the
// enrolled id read from the stored server key. It gives the statement's outcome code.
func connectorTakes(t *testing.T, stand *standIn, settings map[string]string, key, doc *ecdsa.PrivateKey) string {
	t.Helper()
	var reply egret.Reply
	if err := json.Unmarshal(stand.reply, &reply); err != nil || reply.Statement == "" {
		t.Fatalf("the stand-in serves no statement: %v", err)
	}
	encoded, err := egret.MarshalKey(key)
	if err != nil {
		t.Fatal(err)
	}
	store := &egret.MemoryStore{}
	state := egret.State{Trust: egret.Confirmed, ServerKey: encoded}
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}
	pipeline := &apply.Pipeline{
		Pinned: egret.NewPinned(nil, map[string]crypto.PublicKey{pinnedKid: doc.Public()}), Store: store,
		Clock: wallClock{}, Environment: stand.environment,
		Audience: egret.StatementAudience{Server: serverid.Name(lookup(settings)), Project: standInProject},
		ServerID: egret.ServerID(state),
	}
	for _, outcome := range pipeline.Apply(context.Background(), egret.Reply{Statement: reply.Statement}) {
		if outcome.Stream == apply.StatementStream {
			return outcome.Code
		}
	}
	return "no statement outcome"
}

// @obligation AC-70
// TestAC70StandInStatementIsForTheServerTheConnectorChecks guards the Docker Go live proof before CI: the stand-in
// addresses its statement to the server the connector enrolled as, by the name serverid gives when the server has an
// origin (localhost:8444 in the compose road) and by its enrolled id when it has none, and the connector's statement
// audience check takes it. A statement addressed to the environment name was refused statement-audience-mismatch.
func TestAC70StandInStatementIsForTheServerTheConnectorChecks(t *testing.T) {
	cases := map[string]map[string]string{
		"by name":        {serverid.OriginSetting: "https://localhost:8444"},
		"by chosen name": {serverid.OriginSetting: "https://runtime.example.com", serverid.NameSetting: "shop-1"},
		"by enrolled id": {},
	}
	for name, settings := range cases {
		t.Run(name, func(t *testing.T) {
			stand, key, doc := enrolAs(t, settings)
			stand.mu.Lock()
			err := stand.setMode(modeGood)
			stand.mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			if code := connectorTakes(t, stand, settings, key, doc); code != apply.CodeApplied {
				t.Fatalf("the connector gave %s for the stand-in's statement, want %s", code, apply.CodeApplied)
			}
		})
	}
}
