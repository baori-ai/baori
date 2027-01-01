// Package pins reads what an environment's guard says its runs that are not finished need, and holds what the driver
// decides from it.
package pins

import (
	"encoding/json"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// ErrUnread marks an answer of a guard that says nothing of its waiting runs, so nobody may act as if there were none.
var ErrUnread = errors.New("the environment's guard did not say which runs are not finished")

// None is the pins of an environment with no run that is not finished.
func None() contract.PinnedRuns {
	return contract.PinnedRuns{ContractVersion: "1", Releases: []contract.PinnedRunsPinnedReleaseDef{}}
}

// Read reads the pins out of a guard's answer. An empty answer, or one with no list, is ErrUnread.
func Read(raw json.RawMessage) (contract.PinnedRuns, error) {
	var found contract.PinnedRuns
	if err := json.Unmarshal(raw, &found); err != nil || found.ContractVersion != "1" || found.Releases == nil {
		return contract.PinnedRuns{}, ErrUnread
	}
	return found, nil
}

// Digests lists the releases runs that are not finished started on.
func Digests(found contract.PinnedRuns) []string {
	digests := make([]string, 0, len(found.Releases))
	for _, one := range found.Releases {
		digests = append(digests, string(one.ReleaseDigest))
	}
	return digests
}

// NoneLeft refuses, with how many and since when, while any run is not finished.
func NoneLeft(found contract.PinnedRuns) error {
	runs, oldest := counted(found.Releases)
	if old := found.Unrecorded; old != nil {
		if at := string(old.OldestStartedAt); oldest == "" || at < oldest {
			oldest = at
		}
		runs += old.Runs
	}
	if runs == 0 {
		return nil
	}
	return &drivers.RunsWaitingError{Runs: runs, Oldest: oldest}
}

func counted(releases []contract.PinnedRunsPinnedReleaseDef) (int64, string) {
	runs, oldest := int64(0), ""
	for _, one := range releases {
		runs += one.Runs
		if at := string(one.OldestStartedAt); oldest == "" || at < oldest {
			oldest = at
		}
	}
	return runs, oldest
}

// Room refuses a release that would leave more older releases with runs that are not finished than may hold them: 5,
// and one more for each a person keeps, to 10. Runs that name no release count for none.
func Room(found contract.PinnedRuns, next string) error {
	older, allowed := []contract.PinnedRunsPinnedReleaseDef{}, gateevent.OlderReleases
	for _, one := range found.Releases {
		if string(one.ReleaseDigest) == next {
			continue
		}
		older = append(older, one)
		if one.Kept != nil && *one.Kept {
			allowed = min(allowed+1, gateevent.MostOlder)
		}
	}
	if len(older) <= allowed && !found.More {
		return nil
	}
	return full(older, len(older), allowed)
}

// Full is the refusal of one keep more when as many releases are kept as may be.
func Full(found contract.PinnedRuns) error {
	return full(found.Releases, len(found.Releases), gateevent.MostOlder)
}

func full(releases []contract.PinnedRunsPinnedReleaseDef, count, allowed int) error {
	runs, oldest := counted(releases)
	return &drivers.PinLimitError{Releases: count, Allowed: allowed, Runs: runs, Oldest: oldest}
}
