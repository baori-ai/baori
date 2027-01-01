package conformance

import (
	"context"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// beforeTenants is the schema version a store is stepped down to and back from: the one before the newest.
const beforeTenants = 13

func pinned(t suite.T, h Harness) {
	t.Helper()
	t.Run("AC-100 the pins count unfinished runs by the release they started on", func(t suite.T) {
		pinsByRelease(t, fresh(t, h))
	})
	t.Run("AC-104 the runs of one release are listed by id, a page at a time", func(t suite.T) {
		runsOfOneRelease(t, fresh(t, h))
	})
	t.Run("AC-100 an update keeps what the run started on", func(t suite.T) { originStays(t, fresh(t, h)) })
	t.Run("AC-100 at most 100 releases are named, with a more mark", func(t suite.T) { pinsBounded(t, fresh(t, h)) })
	t.Run("AC-100 the pins outlive a step down to 13 and up again", func(t suite.T) { pinsOutliveAStep(t, h) })
}

func runsOfOneRelease(t suite.T, s store.Store) {
	t.Helper()
	seedPins(t, s)
	want := []string{"held1", "parked1", "queued1", "running1", "waiting1"}
	after, got := "", []string{}
	for range want {
		page, err := s.RunsOn(digestOf(1), after, 2)
		must(t, err)
		if len(page) == 0 {
			break
		}
		got, after = append(got, page...), page[len(page)-1]
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the runs of one release are %v, want %v", got, want)
	}
}

func digestOf(n int) string {
	hex := strconv.Itoa(n)
	return "sha256:" + strings.Repeat("a", 64-len(hex)) + hex
}

func startedOn(id, digest, status string, at time.Time) store.Run {
	run := runOf(id, at)
	run.Status = status
	if digest != "" {
		run.Origin = store.Origin{ReleaseDigest: digest, FunctionVersion: "7", SchemaVersion: 14}
	}
	return run
}

// seedPins keeps one run in each status on each of two releases, the second release's an hour later, and one old run
// with no release, and gives the pins they make.
func seedPins(t suite.T, s store.Store) store.PinnedRuns {
	t.Helper()
	unfinished := []string{store.RunRunning, store.RunWaiting, store.RunParked, store.RunQueued, store.RunHeld}
	statuses := append([]string{store.RunCompleted, store.RunStopped, store.RunFailed, store.RunSkipped}, unfinished...)
	for release := range 2 {
		for i, status := range statuses {
			at := noon().Add(time.Duration(release)*time.Hour + time.Duration(i)*time.Minute)
			must(t, s.CreateRun(startedOn(status+strconv.Itoa(release), digestOf(release), status, at)))
		}
	}
	must(t, s.CreateRun(startedOn("old", "", store.RunWaiting, noon().Add(-time.Hour))))
	oldest := noon().Add(4 * time.Minute)
	return store.PinnedRuns{
		Releases: []store.PinnedRelease{
			{Digest: digestOf(0), Runs: len(unfinished), Oldest: oldest},
			{Digest: digestOf(1), Runs: len(unfinished), Oldest: oldest.Add(time.Hour)},
		},
		Unrecorded: store.PinnedRelease{Runs: 1, Oldest: noon().Add(-time.Hour)},
	}
}

func samePins(t suite.T, s store.Store, want store.PinnedRuns) {
	t.Helper()
	got, err := s.PinnedRuns()
	if err != nil {
		t.Fatalf("AC-100 the pins were not read: %v", err)
	}
	got.Unrecorded.Digest = ""
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("AC-100 the pins are %+v, want %+v", got, want)
	}
}

func pinsByRelease(t suite.T, s store.Store) {
	t.Helper()
	samePins(t, s, store.PinnedRuns{Releases: []store.PinnedRelease{}})
	samePins(t, s, seedPins(t, s))
}

func originStays(t suite.T, s store.Store) {
	t.Helper()
	first := startedOn("r1", digestOf(1), store.RunRunning, noon())
	must(t, s.CreateRun(first))
	must(t, s.CreateRun(startedOn("r2", "", store.RunRunning, noon())))
	for _, id := range []string{"r1", "r2"} {
		for _, later := range []store.Origin{{ReleaseDigest: digestOf(2), FunctionVersion: "9"}, {}} {
			run := runOf(id, noon())
			run.Origin, run.Status = later, store.RunParked
			must(t, s.UpdateRun(run))
		}
	}
	got, _, err := s.LoadRun("r1")
	if err != nil || got.Origin != first.Origin || got.Status != store.RunParked {
		t.Fatalf("AC-100 after two updates the run is %+v, %v, want the origin %+v", got, err, first.Origin)
	}
	if got, _, err := s.LoadRun("r2"); err != nil || got.Origin != (store.Origin{}) || got.Status != store.RunParked {
		t.Fatalf("AC-100 an update gave a run with no release %+v, %v", got.Origin, err)
	}
}

func pinsBounded(t suite.T, s store.Store) {
	t.Helper()
	for n := range store.PinnedLimit + 1 {
		at := noon().Add(-time.Duration(n) * time.Second)
		must(t, s.CreateRun(startedOn("r"+strconv.Itoa(n), digestOf(n), store.RunWaiting, at)))
	}
	must(t, s.CreateRun(startedOn("odd", "not a digest", store.RunWaiting, noon())))
	got, err := s.PinnedRuns()
	if err != nil || len(got.Releases) != store.PinnedLimit || !got.More || got.Unrecorded.Runs != 1 ||
		got.Releases[0].Digest != digestOf(store.PinnedLimit) {
		t.Fatalf("AC-100 the pins of 101 releases are %d, more %v, unrecorded %d, %v", len(got.Releases), got.More,
			got.Unrecorded.Runs, err)
	}
}

func pinsOutliveAStep(t suite.T, h Harness) {
	t.Helper()
	durable(t, h)
	s := fresh(t, h)
	stepped, ok := s.(interface {
		Version(ctx context.Context) (int, error)
		StepDown(ctx context.Context) error
	})
	if !ok {
		t.Skip("skipped: this store has no schema version to step down")
	}
	want := seedPins(t, s)
	for {
		version, err := stepped.Version(context.Background())
		must(t, err)
		if version <= beforeTenants {
			break
		}
		must(t, stepped.StepDown(context.Background()))
	}
	samePins(t, h.Reopen(t.Testing(), s), want)
}
