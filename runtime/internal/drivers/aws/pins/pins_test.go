package pins_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/pins"
)

const (
	early = "2026-12-01T09:00:00Z"
	late  = "2026-12-02T09:00:00Z"
)

func digestOf(n int) string { return "sha256:" + strings.Repeat("a", 63) + strconv.Itoa(n) }

// holding is the pins of so many releases, each with two runs, the first ones kept by a person.
func holding(releases, kept int) contract.PinnedRuns {
	found, yes := pins.None(), true
	for n := range releases {
		one := contract.PinnedRunsPinnedReleaseDef{
			ReleaseDigest: contract.Digest(digestOf(n)), Runs: 2, OldestStartedAt: late,
		}
		if n < kept {
			one.Kept = &yes
		}
		found.Releases = append(found.Releases, one)
	}
	return found
}

// @obligation AC-101
func TestAC101AnAnswerThatSaysNothingOfTheRunsIsNoAnswer(t *testing.T) {
	raw, err := json.Marshal(holding(2, 0))
	if err != nil {
		t.Fatal(err)
	}
	found, err := pins.Read(raw)
	if want := []string{digestOf(0), digestOf(1)}; err != nil || !slices.Equal(pins.Digests(found), want) {
		t.Fatalf("AC-101 the pins read %v, %v, want %v", pins.Digests(found), err, want)
	}
	for _, text := range []string{``, `{`, `{}`, `{"contract_version":"1"}`, `{"contract_version":"2","releases":[]}`} {
		if _, err := pins.Read(json.RawMessage(text)); !errors.Is(err, pins.ErrUnread) {
			t.Errorf("AC-101 %q read with %v, want it unread", text, err)
		}
	}
}

// @obligation AC-95
func TestAC95TheRefusalOfARemovalCountsTheRunsWithNoReleaseToo(t *testing.T) {
	if err := pins.NoneLeft(pins.None()); err != nil {
		t.Fatalf("AC-95 no run refused with %v", err)
	}
	found := holding(2, 0)
	found.Unrecorded = &contract.PinnedRunsUnrecorded{Runs: 1, OldestStartedAt: early}
	var waiting *drivers.RunsWaitingError
	if err := pins.NoneLeft(found); !errors.As(err, &waiting) || waiting.Runs != 5 || waiting.Oldest != early {
		t.Fatalf("AC-95 five runs refused with %v", err)
	}
}

// @obligation AC-103
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC103FiveOlderReleasesHaveRoomAndEachKeptOneMakesRoomForOneMoreToTen(t *testing.T) {
	for _, one := range []struct {
		releases, kept, allowed int
		next                    string
		more, room              bool
	}{
		{releases: 5, allowed: 5, room: true},
		{releases: 6, allowed: 5},
		{releases: 6, allowed: 5, next: digestOf(0), room: true},
		{releases: 6, kept: 1, allowed: 6, room: true},
		{releases: 9, kept: 9, allowed: 10, room: true},
		{releases: 10, kept: 9, allowed: 10, room: true},
		{releases: 1, allowed: 5, more: true},
	} {
		found := holding(one.releases, one.kept)
		found.More = one.more
		var full *drivers.PinLimitError
		err := pins.Room(found, one.next)
		if one.room && err == nil {
			continue
		}
		if one.room || !errors.As(err, &full) || full.Allowed != one.allowed || full.Releases != one.releases {
			t.Errorf("AC-103 %+v gave %v", one, err)
		}
	}
	var full *drivers.PinLimitError
	if err := pins.Full(holding(3, 3)); !errors.As(err, &full) || full.Allowed != 10 || full.Runs != 6 ||
		full.Oldest != late {
		t.Errorf("AC-103 one keep too many gave %v", err)
	}
}
