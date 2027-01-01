package gateevent_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
)

func TestAnEventReadsBackAsItWasMadeAndAnyOtherIsRefused(t *testing.T) {
	at := time.Date(2026, 12, 30, 10, 0, 0, 0, time.FixedZone("CET", 3600))
	made := gateevent.New(gateevent.ReleaseStop, gateevent.SignerPerson, "P-1", at)
	made.Issued = "2026-12-30T08:59:00Z"
	raw, err := json.Marshal(made)
	if err != nil {
		t.Fatal(err)
	}
	if read, err := gateevent.Read(raw); err != nil || read != made || read.At != "2026-12-30T09:00:00Z" {
		t.Fatalf("got %+v, %v, want %+v", read, err, made)
	}
	for name, change := range map[string][2]string{
		"another mark":      {`"control",`, `"wake",`},
		"unknown control":   {gateevent.ReleaseStop, "running.remove"},
		"release by Egret":  {`"person"`, `"egret"`},
		"no such signer":    {`"person"`, `"guest"`},
		"nobody":            {`"P-1"`, `""`},
		"a long name":       {`P-1`, strings.Repeat("x", 201)},
		"days of a release": {`"P-1"`, `"P-1","run_folder_days":20`},
		"no time":           {`2026-12-30T09:00:00Z`, `today`},
		"no signing time":   {`,"issued_at":"2026-12-30T08:59:00Z"`, ``},
		"a raise with one":  {gateevent.ReleaseStop, gateevent.RaiseStop},
		"more after it":     {`Z"}`, `Z"} {}`},
		"cut short":         {`Z"}`, `Z"`},
	} {
		text := strings.Replace(string(raw), change[0], change[1], 1)
		if _, err := gateevent.Read([]byte(text)); text == string(raw) || !errors.Is(err, gateevent.ErrRefused) {
			t.Errorf("%s: %s gave %v, want it refused", name, text, err)
		}
	}
}

// made is an event a person signed, changed as a case says.
func made(control string, change func(*gateevent.Event)) gateevent.Event {
	event := gateevent.New(control, gateevent.SignerPerson, "P-1", time.Unix(0, 0))
	change(&event)
	return event
}

// daysOf is an event that sets how many days run folders are kept.
func daysOf(days int) gateevent.Event {
	return made(gateevent.SetFolders, func(e *gateevent.Event) { e.Days = days })
}

// @obligation AC-99 AC-104 AC-106
func TestAC104EachControlHoldsWhatItNeedsAndNothingOfAnother(t *testing.T) {
	const release = "sha256:one"
	for name, one := range map[string]struct {
		event gateevent.Event
		good  bool
	}{
		"keep": {made(gateevent.ChoosePins, func(e *gateevent.Event) {
			e.Release, e.Choice = release, gateevent.Keep
		}), true},
		"cancel": {made(gateevent.ChoosePins, func(e *gateevent.Event) {
			e.Release, e.Choice = release, gateevent.Cancel
		}), true},
		"a choice of nothing":   {made(gateevent.ChoosePins, func(e *gateevent.Event) { e.Release = release }), false},
		"a choice of no run":    {made(gateevent.ChoosePins, func(e *gateevent.Event) { e.Choice = gateevent.Keep }), false},
		"a pull":                {made(gateevent.PullRelease, func(e *gateevent.Event) { e.Release = release }), true},
		"a pull of nothing":     {made(gateevent.PullRelease, func(*gateevent.Event) {}), false},
		"a wake with a release": {made(gateevent.WakeDatabase, func(e *gateevent.Event) { e.Release = release }), false},
		"a choice by Egret": {made(gateevent.ChoosePins, func(e *gateevent.Event) {
			e.Release, e.Choice, e.Signer = release, gateevent.Keep, gateevent.SignerEgret
		}), false},
		"a pull by Egret": {made(gateevent.PullRelease, func(e *gateevent.Event) {
			e.Release, e.Signer = release, gateevent.SignerEgret
		}), false},
		"14 days":           {daysOf(gateevent.LeastDays), true},
		"30 days":           {daysOf(gateevent.MostDays), true},
		"13 days":           {daysOf(gateevent.LeastDays - 1), false},
		"31 days":           {daysOf(gateevent.MostDays + 1), false},
		"a stop, by a gate": {made(gateevent.RaiseStop, func(*gateevent.Event) {}), true},
	} {
		raw, err := json.Marshal(one.event)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = gateevent.Read(raw); (err == nil) != one.good || (err != nil && !errors.Is(err, gateevent.ErrRefused)) {
			t.Errorf("AC-104 %s read with %v, want it good: %v", name, err, one.good)
		}
	}
}
