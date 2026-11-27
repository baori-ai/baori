package main

import (
	"crypto"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

func payloadOfEnvelope(t *testing.T, raw string) []byte {
	t.Helper()
	var envelope dsse.Envelope
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("not an envelope: %v", err)
	}
	payload, err := base64.StdEncoding.DecodeString(envelope.Payload)
	if err != nil {
		t.Fatalf("payload does not read: %v", err)
	}
	return payload
}

// payloadFields gives the top-level fields of an envelope's payload.
func payloadFields(t *testing.T, raw string) map[string]json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payloadOfEnvelope(t, raw), &fields); err != nil {
		t.Fatalf("payload is not an object: %v", err)
	}
	return fields
}

func standInDocuments(t *testing.T) (*documents, *receiver) {
	t.Helper()
	key := newKey(t)
	docs, err := newDocuments(key, "production", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return docs, &receiver{pinned: egret.NewPinned(nil, map[string]crypto.PublicKey{pinnedKid: key.Public()})}
}

// sampleFields gives the top-level property names of a contract sample, so the stand-in's documents can be held to
// the shape the contract names.
func sampleFields(t *testing.T, name string) map[string]bool {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract"), name)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for key := range fields {
		names[key] = true
	}
	return names
}

// @obligation UE-35
// @obligation AC-48
// TestStandInStatementFollowsTheTrimmedC9 proves a good reply's statement holds only the fields the statement sample
// names, and the connector's checks accept it for the stand-in's own project and environment.
func TestStandInStatementFollowsTheTrimmedC9(t *testing.T) {
	docs, connector := standInDocuments(t)
	reply, err := docs.forMode(modeGood)
	if err != nil {
		t.Fatal(err)
	}
	if code, statement := connector.take(reply.Statement); code != applied || statement.CompanyState != "active" ||
		statement.Audience.Project != standInProject || statement.Audience.Server != "production" {
		t.Fatalf("the connector gave %s for %+v, want applied for the stand-in's own project", code, statement)
	}
	for key := range payloadFields(t, reply.Statement) {
		if !sampleFields(t, "conformance/samples/egret-statement.json")[key] {
			t.Fatalf("the statement carries %q, which protocol/egret-statement.json does not name", key)
		}
	}
}

// @obligation UE-35
// @obligation AC-48
// TestStandInKeyRotationNamesTheStatementKeyOnly proves a good reply's key rotation names the statement key as its one
// key with key_use egret-statement, holds only the fields the key-rotation sample names, and the connector applies it.
func TestStandInKeyRotationNamesTheStatementKeyOnly(t *testing.T) {
	docs, connector := standInDocuments(t)
	reply, err := docs.forMode(modeGood)
	if err != nil {
		t.Fatal(err)
	}
	var rotation struct {
		KeyUse string            `json:"key_use"`
		Keys   []json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal(payloadOfEnvelope(t, reply.KeyRotation), &rotation); err != nil {
		t.Fatal(err)
	}
	if rotation.KeyUse != keyUseStatement || len(rotation.Keys) != 1 {
		t.Fatalf("the rotation names %q with %d keys, want the statement key alone", rotation.KeyUse, len(rotation.Keys))
	}
	for key := range payloadFields(t, reply.KeyRotation) {
		if !sampleFields(t, "conformance/samples/key-rotation.json")[key] {
			t.Fatalf("the key rotation carries %q, which key-rotation.json does not name", key)
		}
	}
	if _, _, err := connector.pinned.Rotate(reply.KeyRotation, time.Now(), 0); err != nil {
		t.Fatalf("the connector refused the stand-in's key rotation: %v", err)
	}
}

// @obligation UE-35
// TestStatementRefusesAFieldTheTrimmedC9NoLongerCarries proves the statement a good reply serves reads as the closed
// statement, and that a statement carrying a release digest, a desired state, calls or a permission snapshot of the
// old C9 is refused by the reader, so the stand-in can never serve one of those by accident.
func TestStatementRefusesAFieldTheTrimmedC9NoLongerCarries(t *testing.T) {
	docs, _ := standInDocuments(t)
	reply, err := docs.forMode(modeGood)
	if err != nil {
		t.Fatal(err)
	}
	payload := payloadOfEnvelope(t, reply.Statement)
	if _, err := egret.ReadEgretStatement(payload); err != nil {
		t.Fatalf("the statement the stand-in serves does not read: %v", err)
	}
	for _, field := range []string{"release_digest", "desired", "calls", "trusted_root", "release_bundle"} {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(payload, &fields); err != nil {
			t.Fatal(err)
		}
		fields[field] = json.RawMessage(`"x"`)
		spoiled, _ := json.Marshal(fields)
		if _, err := egret.ReadEgretStatement(spoiled); err == nil {
			t.Fatalf("a statement carrying %q was read", field)
		}
	}
}

// @obligation UE-35
// TestAnUnknownModeIsRefusedByTheDocuments proves the documents refuse a mode they do not know, and that the none mode
// gives a reply with no statement and no rotation.
func TestAnUnknownModeIsRefusedByTheDocuments(t *testing.T) {
	docs, _ := standInDocuments(t)
	if _, err := docs.forMode("desired"); !errors.Is(err, errUnknownMode) {
		t.Fatalf("an unknown mode gave %v, want errUnknownMode", err)
	}
	reply, err := docs.forMode(modeNone)
	if err != nil || reply.Statement != "" || reply.KeyRotation != "" {
		t.Fatalf("the none mode gave %+v (%v)", reply, err)
	}
}
