package command

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Pins is what the runs that are not finished need, as pinned-runs.json: for each release how many and since when, and
// the runs that carry no release. It holds counts, times and digests only.
func Pins(runs interface {
	PinnedRuns() (store.PinnedRuns, error)
},
) (json.RawMessage, error) {
	found, err := runs.PinnedRuns()
	if err != nil {
		return nil, err
	}
	pins := contract.PinnedRuns{
		ContractVersion: "1", More: found.More, Releases: []contract.PinnedRunsPinnedReleaseDef{},
	}
	for _, one := range found.Releases {
		pins.Releases = append(pins.Releases, contract.PinnedRunsPinnedReleaseDef{
			ReleaseDigest: contract.Digest(one.Digest), Runs: int64(one.Runs), OldestStartedAt: secondOf(one.Oldest),
		})
	}
	if found.Unrecorded.Runs > 0 {
		pins.Unrecorded = &contract.PinnedRunsUnrecorded{
			Runs: int64(found.Unrecorded.Runs), OldestStartedAt: secondOf(found.Unrecorded.Oldest),
		}
	}
	return json.Marshal(pins)
}

// PrintPins writes what the runs that are not finished need, as one JSON line.
func PrintPins(out io.Writer, runs interface {
	PinnedRuns() (store.PinnedRuns, error)
},
) error {
	pins, err := Pins(runs)
	if err != nil {
		return fmt.Errorf("guard pins: %w", err)
	}
	_, err = fmt.Fprintln(out, string(pins))
	return err
}

func secondOf(at time.Time) contract.UtcTime { return contract.UtcTime(at.UTC().Format(time.RFC3339)) }
