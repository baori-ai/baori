package sources

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

type catalog struct {
	releases []Release
	err      error
}

func (c catalog) Releases() ([]Release, error) { return c.releases, c.err }

type builds struct {
	mu      sync.Mutex
	removed []string
	err     error
}

func (b *builds) RemoveBuild(_ context.Context, digest string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.err != nil {
		return b.err
	}
	b.removed = append(b.removed, digest)
	return nil
}

func rel(n int, environment string, approved bool) Release {
	return Release{
		Digest: relDigest(n), SourceDigest: srcDigest(n), Environment: environment, Sequence: int64(n),
		ProductionApproved: approved,
	}
}

func sweeper(store chain.SourceStore, b Builds, releases []Release, keep int) Retention {
	return Retention{
		Sources: store, Builds: b, Catalog: catalog{releases: releases}, Clock: &clock{now: epoch()}, RollbackKeep: keep,
	}
}

func srcDigest(n int) string { return digestOfBytes([]byte("source-" + strconv.Itoa(n))) }
func relDigest(n int) string { return digestOfBytes([]byte("release-" + strconv.Itoa(n))) }

func epoch() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC) }

const production = "production"

// stock stores the archives of the digests, each stored at the given age before epoch.
func stock(t *testing.T, ages map[string]time.Duration) *Store {
	t.Helper()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for digest, age := range ages {
		if err := os.WriteFile(store.archive(strings.TrimPrefix(digest, "sha256:")), []byte("a"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := epoch().Add(-age)
		if err := os.Chtimes(store.archive(strings.TrimPrefix(digest, "sha256:")), at, at); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func digestsOf(t *testing.T, store *Store) []string {
	t.Helper()
	list, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, entry := range list {
		out = append(out, entry.Digest)
	}
	slices.Sort(out)
	return out
}

// @obligation AC-19
// TestRetentionKeepsFivePlusStaging proves that with seven production-approved releases and two staging releases,
// each with a source and a build, a sweep with rollback_keep 5 leaves exactly the five latest production sources and
// builds and the two staging ones.
func TestRetentionKeepsFivePlusStaging(t *testing.T) {
	ages := map[string]time.Duration{}
	var releases []Release
	for n := 1; n <= 7; n++ {
		releases = append(releases, rel(n, production, true))
		ages[srcDigest(n)] = time.Hour
	}
	for n := 8; n <= 9; n++ {
		releases = append(releases, rel(n, "staging", false))
		ages[srcDigest(n)] = time.Hour
	}
	store := stock(t, ages)
	removed := &builds{}
	sweep := sweeper(store, removed, releases, 5)
	report, err := sweep.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{srcDigest(3), srcDigest(4), srcDigest(5), srcDigest(6), srcDigest(7), srcDigest(8), srcDigest(9)}
	slices.Sort(want)
	if got := digestsOf(t, store); !slices.Equal(got, want) {
		t.Errorf("got sources %v, want %v", got, want)
	}
	slices.Sort(removed.removed)
	wantBuilds := []string{relDigest(1), relDigest(2)}
	slices.Sort(wantBuilds)
	if !slices.Equal(removed.removed, wantBuilds) || len(report.Sources) != 2 || len(report.Builds) != 2 {
		t.Errorf("got builds removed %v and report %+v, want releases 1 and 2 only", removed.removed, report)
	}
}

// @obligation AC-50
// TestOrphanSweep proves an archive named by none of the last 10 releases of any environment is removed only once it
// is older than 7 days: the 8 day old one goes, the 6 day old one stays, and one in the rollback_keep set stays.
func TestOrphanSweep(t *testing.T) {
	day := 24 * time.Hour
	kept := rel(1, production, true)
	store := stock(t, map[string]time.Duration{srcDigest(1): 30 * day, srcDigest(20): 8 * day, srcDigest(21): 6 * day})
	sweep := sweeper(store, &builds{}, []Release{kept}, 0)
	if _, err := sweep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{srcDigest(1), srcDigest(21)}
	slices.Sort(want)
	if got := digestsOf(t, store); !slices.Equal(got, want) {
		t.Errorf("got sources %v, want %v", got, want)
	}
}

// TestRetentionKeepsASourceTwoReleasesShare proves an aged-out release whose source a kept release also names keeps
// the source, though its build goes, and a named source of a pending release stays however old it is.
func TestRetentionKeepsASourceTwoReleasesShare(t *testing.T) {
	releases := []Release{
		{Digest: relDigest(1), SourceDigest: srcDigest(1), Environment: production, Sequence: 1, ProductionApproved: true},
		{Digest: relDigest(2), SourceDigest: srcDigest(1), Environment: production, Sequence: 2, ProductionApproved: true},
		{Digest: relDigest(3), SourceDigest: srcDigest(3), Environment: production, Sequence: 3},
	}
	store := stock(t, map[string]time.Duration{srcDigest(1): time.Hour, srcDigest(3): 90 * 24 * time.Hour})
	removed := &builds{}
	sweep := sweeper(store, removed, releases, 1)
	if _, err := sweep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{srcDigest(1), srcDigest(3)}
	slices.Sort(want)
	if got := digestsOf(t, store); !slices.Equal(got, want) || !slices.Equal(removed.removed, []string{relDigest(1)}) {
		t.Errorf("got sources %v and builds removed %v, want both sources and release 1's build gone", got, removed.removed)
	}
}

// TestRetentionOnlyNamesTheNewestTenOfAnEnvironment proves a source named only by the 11th newest release of an
// environment counts as unnamed and goes once it is old enough, while the 10th newest still names its source.
func TestRetentionOnlyNamesTheNewestTenOfAnEnvironment(t *testing.T) {
	var releases []Release
	ages := map[string]time.Duration{}
	for n := 1; n <= 11; n++ {
		releases = append(releases, rel(n, "preview", false))
		ages[srcDigest(n)] = 30 * 24 * time.Hour
	}
	store := stock(t, ages)
	sweep := sweeper(store, &builds{}, releases, 0)
	if _, err := sweep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := digestsOf(t, store)
	if len(got) != 10 || slices.Contains(got, srcDigest(1)) || !slices.Contains(got, srcDigest(2)) {
		t.Errorf("got %d sources %v, want release 1's source gone and the rest kept", len(got), got)
	}
}

// TestRetentionCarriesOnPastAFailedBuildRemoval proves a build that cannot be removed is returned by name, and the
// sweep carries on with the rest.
func TestRetentionCarriesOnPastAFailedBuildRemoval(t *testing.T) {
	releases := []Release{rel(1, production, true), rel(2, production, true)}
	ages := map[string]time.Duration{srcDigest(1): time.Hour, srcDigest(2): time.Hour, srcDigest(9): 30 * 24 * time.Hour}
	store := stock(t, ages)
	sweep := sweeper(store, &builds{err: errors.New("busy")}, releases, 1)
	report, err := sweep.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), relDigest(1)) || len(report.Builds) != 0 {
		t.Errorf("got %v and %+v, want the build failure named", err, report)
	}
	got := digestsOf(t, store)
	if slices.Contains(got, srcDigest(1)) || slices.Contains(got, srcDigest(9)) || !slices.Contains(got, srcDigest(2)) {
		t.Errorf("got sources %v, want the sweep to carry on past the failure", got)
	}
}

// TestRetentionStopsWhenItCannotReadItsInputs proves a catalog or a source list that cannot be read stops the sweep
// with an error.
func TestRetentionStopsWhenItCannotReadItsInputs(t *testing.T) {
	broken := Retention{Sources: stock(t, nil), Catalog: catalog{err: errors.New("x")}}
	if _, err := broken.Run(context.Background()); err == nil {
		t.Error("got no error for a catalog that cannot be read, want one")
	}
	if _, err := (Retention{Sources: failList{}, Catalog: catalog{}}).Run(context.Background()); err == nil {
		t.Error("got no error for a source list that cannot be read, want one")
	}
}

// TestRetentionNamesASourceThatWillNotGo proves a source removal that fails is returned by digest.
func TestRetentionNamesASourceThatWillNotGo(t *testing.T) {
	old := stock(t, map[string]time.Duration{srcDigest(7): 30 * 24 * time.Hour})
	failing := Retention{Sources: failRemove{old}, Builds: &builds{}, Catalog: catalog{}, Clock: &clock{now: epoch()}}
	if _, err := failing.Run(context.Background()); err == nil || !strings.Contains(err.Error(), srcDigest(7)) {
		t.Errorf("got %v, want the source that would not go named", err)
	}
}

type failList struct{ chain.SourceStore }

func (failList) List() ([]chain.SourceEntry, error) { return nil, errors.New("x") }

type failRemove struct{ *Store }

func (failRemove) Remove(string) error { return errors.New("locked") }

// TestEverySweepsUntilTheClockStopsIt proves the loop sweeps, reports each failure and stops when the clock's sleep
// ends.
func TestEverySweepsUntilTheClockStopsIt(t *testing.T) {
	at := &clock{now: epoch()}
	count := 0
	sweep := Retention{
		Sources: stock(t, nil), Builds: &builds{}, Catalog: catalog{err: errors.New("x")},
		Clock: &stopAfter{clock: at, stop: 3, count: &count},
	}
	var seen []error
	sweep.Every(context.Background(), time.Hour, func(err error) { seen = append(seen, err) })
	if len(seen) != 3 || at.Now() != epoch().Add(2*time.Hour) {
		t.Errorf("got %d failures and time %v, want three sweeps an hour apart", len(seen), at.Now())
	}
}

type stopAfter struct {
	*clock
	stop  int
	count *int
}

func (s *stopAfter) Sleep(ctx context.Context, d time.Duration) error {
	*s.count++
	if *s.count >= s.stop {
		return context.Canceled
	}
	return s.clock.Sleep(ctx, d)
}

// @obligation EF-08
// @obligation AC-10
// TestEF08RetentionNoLongerKeepsTheLastPersonSignedRelease proves the source of an environment's last person-signed
// release is not kept past the normal window while test-key releases follow it: at the window edge the newest 10
// stay and the 11th goes, person-signed or not.
func TestEF08RetentionNoLongerKeepsTheLastPersonSignedRelease(t *testing.T) {
	var releases []Release
	ages := map[string]time.Duration{}
	for n := 1; n <= 13; n++ {
		release := rel(n, "preview", false)
		release.PersonSigned = n <= 3
		releases = append(releases, release)
		ages[srcDigest(n)] = 30 * 24 * time.Hour
	}
	store := stock(t, ages)
	if _, err := sweeper(store, &builds{}, releases, 0).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := digestsOf(t, store)
	if !slices.Contains(got, srcDigest(4)) || slices.Contains(got, srcDigest(3)) || len(got) != NamedWindow {
		t.Errorf("got %d sources %v, want the newest 10 alone and the person-signed release 3 gone", len(got), got)
	}
}
