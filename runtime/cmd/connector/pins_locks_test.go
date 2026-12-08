package main

import (
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/connector/egretpins"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
)

// egretRecords is the key records Egret publishes for one generation of its long-lived locks.
func egretRecords(t *testing.T) string {
	t.Helper()
	g := twolock.Generation{ID: "g1"}
	for _, alg := range twolock.Required() {
		k, _, err := cryptojob.NewSigningKey(suite.JobSignLongLived, alg, g.ID, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		g.Keys = append(g.Keys, k)
	}
	raw, err := json.Marshal(g.Records(time.Now().Add(-time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// When Egret publishes its key records, the connector pins them by generation; records that are not a list, or a
// list the two-lock rule refuses, stop the connector with a sentence.
func TestPinnedOfPinsEgretsPublishedKeyRecordsByGeneration(t *testing.T) {
	pinned, err := egretpins.Pinned(envFrom(map[string]string{egretpins.KeyRecordsSetting: egretRecords(t)}))
	if err != nil || len(pinned.StatementKeys()) != len(twolock.Required()) {
		t.Fatalf("the published records pinned %d keys: %v", len(pinned.StatementKeys()), err)
	}
	for value, want := range map[string]string{"not json": "not a JSON list", "[]": "pinned Egret keys are refused"} {
		if _, err := egretpins.Pinned(envFrom(map[string]string{egretpins.KeyRecordsSetting: value})); err == nil ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("%q gave %v", value, err)
		}
	}
}
