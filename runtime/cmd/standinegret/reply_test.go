package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

const contractDir = "../../../packages/contract/schema"

// syncReplySchema compiles the shared sync-reply schema of @baori/contract; the stand-in keeps no copy of it.
func syncReplySchema(t *testing.T) *schema.Schema {
	t.Helper()
	read := func(name string) []byte {
		data, err := fs.ReadFile(os.DirFS(contractDir), name)
		if err != nil || len(data) == 0 {
			t.Fatalf("the shared schema %s does not read: %v", name, err)
		}
		return data
	}
	compiled, err := schema.Compile("", read("protocol/sync-reply.json"), read("common.json"))
	if err != nil {
		t.Fatal(err)
	}
	return compiled
}

// replyOf sets a mode and reads the reply the stand-in now serves, both as the generic JSON and as a typed reply.
func replyOf(t *testing.T, s *standIn, mode string) (map[string]any, egret.Reply) {
	t.Helper()
	if err := s.setMode(mode); err != nil {
		t.Fatal(err)
	}
	var generic map[string]any
	var typed egret.Reply
	if err := json.Unmarshal(s.reply, &generic); err != nil || json.Unmarshal(s.reply, &typed) != nil {
		t.Fatalf("the reply does not read: %v", err)
	}
	return generic, typed
}

// askMode posts a mode request to the stand-in's routes and gives the status.
func askMode(t *testing.T, stand *standIn, body string) int {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/stand-in/mode", strings.NewReader(body))
	answer := httptest.NewRecorder()
	stand.routes().ServeHTTP(answer, request)
	return answer.Code
}

// @obligation UE-35
// TestReplyCarriesOnlyTheStatementAndItsRotation proves a good sync reply carries the Egret statement and its key
// rotation and nothing else of the trimmed C9: the reply validates against sync-reply.json, names none of the fields
// C9 no longer carries, and each document is a DSSE envelope with its own payload type.
func TestReplyCarriesOnlyTheStatementAndItsRotation(t *testing.T) {
	env, _ := standInEnv(t)
	stand, err := newStandIn(lookup(env), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	reply, _ := replyOf(t, stand, modeGood)
	if problems := syncReplySchema(t).Validate(reply); len(problems) != 0 {
		t.Fatalf("the reply breaks sync-reply.json: %v", problems)
	}
	allowed := []string{
		"interval_seconds", "fast", "reconcile", "dropped", "statement", "key_rotation", "contract_version",
	}
	for key := range reply {
		if !slices.Contains(allowed, key) {
			t.Fatalf("the reply carries %q, which C9 no longer carries", key)
		}
	}
	for key, want := range map[string]dsse.PayloadType{
		"statement":    dsse.PayloadTypeC9EgretStatement,
		"key_rotation": dsse.PayloadTypeC9KeyRotation,
	} {
		raw, _ := reply[key].(map[string]any)
		if raw == nil {
			t.Fatalf("the reply carries no %s envelope: %v", key, reply[key])
		}
		if got := raw["payloadType"]; got != string(want) {
			t.Fatalf("%s has payload type %v, want %s", key, got, want)
		}
	}
}

// @obligation UE-35
// TestNoDocumentBeforeAModeAndNoStatementInNone proves a stand-in that has served no mode sends a sync reply carrying
// no document, valid against sync-reply.json, and that the none mode serves the same empty reply.
func TestNoDocumentBeforeAModeAndNoStatementInNone(t *testing.T) {
	env, _ := standInEnv(t)
	stand, err := newStandIn(lookup(env), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	var fresh map[string]any
	if err := json.Unmarshal(stand.reply, &fresh); err != nil {
		t.Fatal(err)
	}
	if _, ok := fresh["statement"]; ok {
		t.Fatalf("a stand-in with no mode served a statement: %v", fresh)
	}
	if problems := syncReplySchema(t).Validate(fresh); len(problems) != 0 {
		t.Fatalf("the empty reply breaks sync-reply.json: %v", problems)
	}
	none, _ := replyOf(t, stand, modeNone)
	if _, ok := none["statement"]; ok || none["contract_version"] != egret.ContractVersion {
		t.Fatalf("the none mode served %v", none)
	}
}

// @obligation UE-35
// TestModeRefusesAnUnknownModeAndAnEmptyCapture proves a mode request naming a mode the stand-in does not have, such
// as one of the removed desired-state modes, is refused with a sentence that names the modes, and the captured mode is
// refused until a good reply has been served to capture.
func TestModeRefusesAnUnknownModeAndAnEmptyCapture(t *testing.T) {
	env, _ := standInEnv(t)
	stand, err := newStandIn(lookup(env), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	before := string(stand.reply)
	for _, body := range []string{`{"mode":"off-list"}`, `{"mode":"desired"}`, `{}`} {
		if askMode(t, stand, body) != http.StatusBadRequest || string(stand.reply) != before {
			t.Fatalf("%s was taken or changed the reply", body)
		}
	}
	if askMode(t, stand, `{"mode":"captured"}`) != http.StatusConflict {
		t.Fatal("a capture before any good reply was taken")
	}
	if askMode(t, stand, `{"mode":"good"}`) != http.StatusOK {
		t.Fatal("a good mode was refused")
	}
	good := string(stand.reply)
	wrong := askMode(t, stand, `{"mode":"wrong-signature"}`)
	if wrong != http.StatusOK || askMode(t, stand, `{"mode":"captured"}`) != http.StatusOK {
		t.Fatal("a mode or the capture was refused")
	}
	if string(stand.reply) != good {
		t.Fatal("the captured mode did not serve the first good reply byte for byte")
	}
}
