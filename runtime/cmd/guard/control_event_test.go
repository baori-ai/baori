package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// eventServing is the guard a control event is done on, over a store kept at a path.
func eventServing(t *testing.T, store string) serving {
	t.Helper()
	opts := options(t)
	opts.Store, opts.StoreConfig, opts.Connections = store, storeChoice, ".baori/connections.json"
	return serving{options: opts, logger: discard(), clock: fixedClock{}, waking: true}
}

// @obligation AC-85
func TestAC85TheGuardsOwnCommandRaisesTheStopOnItsKeptStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guard.db")
	event := gateevent.New(gateevent.RaiseStop, gateevent.SignerEgret, "egret", time.Now())
	var out bytes.Buffer
	if err := controlEvent(t.Context(), eventServing(t, path), event, &out); err != nil {
		t.Fatal(err)
	}
	var answer gateevent.Answer
	if err := json.Unmarshal(out.Bytes(), &answer); err != nil || answer.InForce != store.ControlEmergencyStop {
		t.Fatalf("AC-85 the command printed %s, %v", out.String(), err)
	}
	s := eventServing(t, path)
	opened, err := startStore(t.Context(), &s)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	if held, err := opened.Control(); err != nil || held.Action != store.ControlEmergencyStop {
		t.Fatalf("AC-85 the store holds %+v, %v after the command ended", held, err)
	}
}

func TestAControlEventIsRefusedWithNoKeptStoreOrWhenItDoesNotRead(t *testing.T) {
	event := gateevent.New(gateevent.RaiseStop, gateevent.SignerEgret, "egret", time.Now())
	err := controlEvent(t.Context(), eventServing(t, storeMemory), event, &bytes.Buffer{})
	if !errors.Is(err, errNoKeptStore) {
		t.Errorf("a guard that keeps nothing gave %v", err)
	}
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	for text, args := range map[string][]string{"{}": nil, string(raw): {"--no-such-flag"}} {
		if err := run(append([]string{"controls", controlEventName, text}, args...)); err == nil {
			t.Errorf("%s %v was taken", text, args)
		}
	}
}
