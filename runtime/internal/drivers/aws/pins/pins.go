// Package pins reads what an environment's guard says its runs that are not finished need, and holds what the driver
// decides from it.
package pins

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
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
	var runs int64
	started := []string{}
	for _, one := range found.Releases {
		runs, started = runs+one.Runs, append(started, string(one.OldestStartedAt))
	}
	if old := found.Unrecorded; old != nil {
		runs, started = runs+old.Runs, append(started, string(old.OldestStartedAt))
	}
	if runs == 0 {
		return nil
	}
	return &drivers.RunsWaitingError{Runs: runs, Oldest: slices.Min(started)}
}
