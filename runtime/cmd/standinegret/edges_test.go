package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

func TestAnUnnamedRefusalIsAMalformedEnvelope(t *testing.T) {
	w := httptest.NewRecorder()
	refuse(w, errors.New("other"))
	var body map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusUnauthorized || body[keyCode] != string(dsse.CodeMalformedEnvelope) {
		t.Fatalf("got %d %v, want 401 malformed-envelope", w.Code, body)
	}
}

func TestAStandInThatCannotStartExitsOne(t *testing.T) {
	if code := runMain(nil, lookup(nil), func(*http.Server) error { return nil }); code != 1 {
		t.Fatalf("got exit %d, want 1", code)
	}
}

func TestAConfirmedKeyThatDoesNotReadEnrolsNothing(t *testing.T) {
	env, _ := standInEnv(t)
	now := time.Now()
	for name, public := range map[string]string{"not base64": "%%%", "not a key": "AAAA"} {
		stand, err := newStandIn(lookup(env), time.Now)
		if err != nil {
			t.Fatal(err)
		}
		code := stand.registry.Issue(stand.environment, now)
		if err := stand.registry.Redeem(stand.environment, code, public, now); err != nil {
			t.Fatal(err)
		}
		if err := stand.registry.Confirm(stand.environment, "a", "b", "a", "b", now); err != nil {
			t.Fatal(err)
		}
		if stand.connectorKey() != nil {
			t.Errorf("%s: a key that does not read was enrolled", name)
		}
	}
}
