package command_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/controls/command"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// counted is a run database that answers its pins as given.
type counted struct {
	pins store.PinnedRuns
	err  error
}

func (c counted) PinnedRuns() (store.PinnedRuns, error) { return c.pins, c.err }

// @obligation AC-100
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC100ThePinsPrintAsOneLineOfCountsAndTimes(t *testing.T) {
	at, digest := time.Date(2026, 12, 1, 10, 0, 0, 5, time.FixedZone("CET", 3600)), "sha256:"+strings.Repeat("a", 64)
	runs := counted{pins: store.PinnedRuns{
		Releases: []store.PinnedRelease{{Digest: digest, Runs: 2, Oldest: at}}, More: true,
		Unrecorded: store.PinnedRelease{Runs: 1, Oldest: at.Add(-time.Hour)},
	}}
	var out bytes.Buffer
	if err := command.PrintPins(&out, runs); err != nil {
		t.Fatal(err)
	}
	var pins contract.PinnedRuns
	if err := json.Unmarshal(out.Bytes(), &pins); err != nil || strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("AC-100 it printed %q, %v", out.String(), err)
	}
	if one := pins.Releases[0]; !pins.More || one.Runs != 2 || one.OldestStartedAt != "2026-12-01T09:00:00Z" {
		t.Errorf("AC-100 the pins are %+v", pins)
	}
	if old := pins.Unrecorded; old == nil || old.Runs != 1 || old.OldestStartedAt != "2026-12-01T08:00:00Z" {
		t.Errorf("AC-100 the runs with no release are %+v", old)
	}
	gone := errors.New("the database is gone")
	if err := command.PrintPins(&out, counted{err: gone}); !errors.Is(err, gone) {
		t.Errorf("AC-100 runs that do not read gave %v", err)
	}
}
