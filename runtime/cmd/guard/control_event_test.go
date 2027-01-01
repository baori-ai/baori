package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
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

// @obligation AC-99
func TestAC99TheGatesDaysAreKeptInTheStoreAndReadByTheDailySweepOnLambda(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guard.db")
	event := gateevent.New(gateevent.SetFolders, gateevent.SignerEgret, "egret", time.Now())
	event.Days = 30
	var out bytes.Buffer
	if err := controlEvent(t.Context(), eventServing(t, path), event, &out); err != nil {
		t.Fatal(err)
	}
	var answer gateevent.Answer
	if err := json.Unmarshal(out.Bytes(), &answer); err != nil || answer.Days != 30 || answer.DaysInForce != 30 {
		t.Fatalf("AC-99 the command printed %s, %v", out.String(), err)
	}
	s := eventServing(t, path)
	if leastDaysOf(s) != nil {
		t.Fatal("AC-99 a guard with no store has least days")
	}
	opened, err := startStore(t.Context(), &s)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	s.kept = &opened
	s.env = func(string) string { return "" }
	if leastDaysOf(s) != nil {
		t.Fatal("AC-99 a guard on a server has a location gate's days")
	}
	s.env = func(string) string { return "baori-acme-staging" }
	if days, err := leastDaysOf(s)(t.Context()); err != nil || days != 30 {
		t.Fatalf("AC-99 the sweep keeps folders %d days, %v", days, err)
	}
}

// @obligation AC-104
func TestAC104TheGuardsOwnCommandKeepsAReleaseAndSaysSoInItsPins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guard.db")
	digest := "sha256:" + strings.Repeat("ab", 32)
	s := eventServing(t, path)
	opened, err := startStore(t.Context(), &s)
	if err != nil {
		t.Fatal(err)
	}
	err = opened.CreateRun(store.Run{
		ID: "run_1", Status: store.RunParked, Created: time.Now(), Origin: store.Origin{ReleaseDigest: digest},
	})
	if err = errors.Join(err, opened.Close()); err != nil {
		t.Fatal(err)
	}
	keep := gateevent.New(gateevent.ChoosePins, gateevent.SignerPerson, "sara", time.Now())
	keep.Release, keep.Choice = digest, gateevent.Keep
	if err := controlEvent(t.Context(), eventServing(t, path), keep, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	pull := gateevent.New(gateevent.PullRelease, gateevent.SignerPerson, "sara", time.Now())
	pull.Release = digest
	for _, want := range []string{`"already":false`, `"already":true`} {
		var said bytes.Buffer
		if err := controlEvent(t.Context(), eventServing(t, path), pull, &said); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(said.String(), `"already":true`) != strings.Contains(want, "true") {
			t.Fatalf("a pull answered %s, want %s", said.String(), want)
		}
	}
	var out bytes.Buffer
	read := gateevent.New(gateevent.ReadPins, gateevent.SignerEgret, "egret", time.Now())
	if err := controlEvent(t.Context(), eventServing(t, path), read, &out); err != nil {
		t.Fatal(err)
	}
	if text := out.String(); !strings.Contains(text, `"kept":true`) || !strings.Contains(text, digest) {
		t.Fatalf("AC-104 the pins are %s", text)
	}
}
