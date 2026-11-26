package sources

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// The retention numbers: rollback_keep defaults to 5 production-approved releases, the newest 10 releases of each
// environment name the sources that are still wanted, and an archive no release names is removed once it is older
// than 7 days.
const (
	DefaultRollbackKeep = 5
	NamedWindow         = 10
	OrphanAge           = 7 * 24 * time.Hour
	EnvStaging          = "staging"
)

// Release is one release as retention sees it: its digest, the digest of its source archive, its environment, its
// sequence, whether production approved it, whether it is the release an environment runs now, whether an approval
// is still pending on it, and whether a person signed it. It carries no key, name or reach value.
type Release struct {
	Digest             string
	SourceDigest       string
	Environment        string
	Sequence           int64
	ProductionApproved bool
	Serving            bool
	AwaitingApproval   bool
	PersonSigned       bool
}

// Catalog lists every release the server has admitted, in any order.
type Catalog interface {
	Releases() ([]Release, error)
}

// Builds removes the build folder of a release (builds/<release-digest>/) and its image. The server builder owns it.
type Builds interface {
	RemoveBuild(ctx context.Context, releaseDigest string) error
}

// Retention sweeps the sources and builds no release needs. It keeps the sources and builds of the last RollbackKeep
// production-approved releases, of every release on staging, of every release an environment runs now, of every
// release an approval is pending on and of the last person-signed release of each environment, which the AI diff
// compares the releases after it with (AF-D109); the build of any other production-approved release, and of any
// other release outside the newest 10 of its environment, is removed at once, with its source when no kept release
// names it; an archive named by none of the newest 10 releases of any environment is removed once it is older than 7
// days. Removal goes through the SourceStore and Builds seams.
type Retention struct {
	Sources      chain.SourceStore
	Builds       Builds
	Catalog      Catalog
	Clock        seams.Clock
	RollbackKeep int
}

// Report says what one sweep removed.
type Report struct {
	Sources []string
	Builds  []string
}

// Run sweeps once. It keeps going past a removal that fails and returns the failures joined, with what it did remove.
func (r Retention) Run(ctx context.Context) (Report, error) {
	releases, err := r.Catalog.Releases()
	if err != nil {
		return Report{}, fmt.Errorf("reading the releases for the retention sweep: %w", err)
	}
	entries, err := r.Sources.List()
	if err != nil {
		return Report{}, fmt.Errorf("listing the sources for the retention sweep: %w", err)
	}
	kept, named := plan(releases, r.rollbackKeep())
	var report Report
	failures := r.dropAgedOut(ctx, releases, kept, entries, &report)
	failures = append(failures, r.dropOrphans(releases, kept, named, entries, &report)...)
	return report, errors.Join(failures...)
}

// dropAgedOut removes the build, and the source when no kept release names it, of each release that is not kept
// and is production-approved or outside the newest 10 of its environment.
func (r Retention) dropAgedOut(ctx context.Context, releases []Release, kept map[string]bool,
	entries []chain.SourceEntry, report *Report,
) []error {
	var failures []error
	recent := window(releases)
	for _, release := range releases {
		if kept[release.Digest] || (!release.ProductionApproved && recent[release.Digest]) {
			continue
		}
		failures = append(failures, r.dropBuild(ctx, release.Digest, report))
		if !sourceKept(releases, kept, release.SourceDigest) {
			failures = append(failures, r.dropSource(release.SourceDigest, entries, report))
		}
	}
	return failures
}

// dropOrphans removes each archive that no kept release and none of the newest releases names, once it is older than
// OrphanAge.
func (r Retention) dropOrphans(releases []Release, kept, named map[string]bool, entries []chain.SourceEntry,
	report *Report,
) []error {
	var failures []error
	now := r.Clock.Now()
	for _, entry := range entries {
		if slices.Contains(report.Sources, entry.Digest) || sourceKept(releases, kept, entry.Digest) || named[entry.Digest] {
			continue
		}
		if now.Sub(entry.StoredAt) > OrphanAge {
			failures = append(failures, r.dropSource(entry.Digest, entries, report))
		}
	}
	return failures
}

func (r Retention) rollbackKeep() int {
	if r.RollbackKeep > 0 {
		return r.RollbackKeep
	}
	return DefaultRollbackKeep
}

func (r Retention) dropBuild(ctx context.Context, releaseDigest string, report *Report) error {
	if err := r.Builds.RemoveBuild(ctx, releaseDigest); err != nil {
		return fmt.Errorf("removing the build of release %s: %w", releaseDigest, err)
	}
	report.Builds = append(report.Builds, releaseDigest)
	return nil
}

func (r Retention) dropSource(digest string, entries []chain.SourceEntry, report *Report) error {
	if !slices.ContainsFunc(entries, func(e chain.SourceEntry) bool { return e.Digest == digest }) {
		return nil
	}
	if err := r.Sources.Remove(digest); err != nil {
		return fmt.Errorf("removing the source %s: %w", digest, err)
	}
	report.Sources = append(report.Sources, digest)
	return nil
}

// plan gives the release digests to keep (the newest keep production-approved ones, every staging one, the ones an
// environment runs now, the ones an approval is pending on and the last person-signed one of each environment) and
// the source digests the newest NamedWindow releases of any environment name.
func plan(releases []Release, keep int) (map[string]bool, map[string]bool) {
	var production []Release
	kept, named := map[string]bool{}, map[string]bool{}
	for _, release := range releases {
		if release.ProductionApproved {
			production = append(production, release)
		}
		if release.Environment == EnvStaging || release.Serving || release.AwaitingApproval {
			kept[release.Digest] = true
		}
	}
	for _, release := range newest(production, keep) {
		kept[release.Digest] = true
	}
	for _, release := range lastPersonSigned(releases) {
		kept[release.Digest] = true
	}
	for digest := range window(releases) {
		named[sourceOf(releases, digest)] = true
	}
	return kept, named
}

// lastPersonSigned gives the newest person-signed release of each environment.
func lastPersonSigned(releases []Release) map[string]Release {
	signed := map[string]Release{}
	for _, release := range releases {
		if last, ok := signed[release.Environment]; release.PersonSigned && (!ok || release.Sequence > last.Sequence) {
			signed[release.Environment] = release
		}
	}
	return signed
}

// window gives the digests of the newest NamedWindow releases of each environment.
func window(releases []Release) map[string]bool {
	byEnv := map[string][]Release{}
	for _, release := range releases {
		byEnv[release.Environment] = append(byEnv[release.Environment], release)
	}
	recent := map[string]bool{}
	for _, list := range byEnv {
		for _, release := range newest(list, NamedWindow) {
			recent[release.Digest] = true
		}
	}
	return recent
}

func sourceOf(releases []Release, digest string) string {
	index := slices.IndexFunc(releases, func(r Release) bool { return r.Digest == digest })
	return releases[index].SourceDigest
}

func newest(list []Release, n int) []Release {
	sorted := slices.Clone(list)
	slices.SortFunc(sorted, func(a, b Release) int { return cmp.Compare(b.Sequence, a.Sequence) })
	return sorted[:min(n, len(sorted))]
}

// sourceKept reports whether a kept release names the source digest.
func sourceKept(releases []Release, kept map[string]bool, digest string) bool {
	return slices.ContainsFunc(releases, func(r Release) bool { return kept[r.Digest] && r.SourceDigest == digest })
}

// Every sweeps once an interval until the context ends, handing each failure to onError. A failed sweep is tried again
// at the next interval; nothing a sweep did not finish is lost.
func (r Retention) Every(ctx context.Context, interval time.Duration, onError func(error)) {
	for {
		if _, err := r.Run(ctx); err != nil {
			onError(err)
		}
		if r.Clock.Sleep(ctx, interval) != nil {
			return
		}
	}
}
