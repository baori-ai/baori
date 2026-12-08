package observe

import (
	"regexp"
	"slices"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/asks"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// shapeDigest, shapeEnvironment and shapeCode are the shapes a refused release must have to be reported; one off
// them is not kept, so the observed state Egret is sent always reads.
var (
	shapeDigest      = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	shapeEnvironment = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	shapeCode        = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
)

// Releases keeps which releases the road refused, newest first and at most asks.MaxRefusedReleases. A release refused
// again for the same reason in the same environment is one entry, moved to the front with the new time. It holds the
// release digest, the environment, the reason code and the time, nothing else.
type Releases struct {
	mu    sync.Mutex
	clock seams.Clock
	list  []egret.RefusedRelease
}

// NewReleases returns an empty list over a clock.
func NewReleases(clock seams.Clock) *Releases {
	return &Releases{clock: clock}
}

// RefusedRelease keeps one refused release. It satisfies apply.ReleaseRecorder.
func (r *Releases) RefusedRelease(environment, release, code string) {
	if !shapeDigest.MatchString(release) || !shapeEnvironment.MatchString(environment) ||
		!shapeCode.MatchString(code) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list = slices.DeleteFunc(r.list, func(have egret.RefusedRelease) bool {
		return have.Release == release && have.Environment == environment && have.Code == code
	})
	r.list = slices.Insert(r.list, 0, egret.RefusedRelease{
		Release: release, Environment: environment, Code: code, At: r.clock.Now().Unix(),
	})
	if len(r.list) > asks.MaxRefusedReleases {
		r.list = r.list[:asks.MaxRefusedReleases]
	}
}

// List gives a copy of the kept releases, newest first; it is the Observer's Releases lister.
func (r *Releases) List() []egret.RefusedRelease {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.list)
}

// Recording counts a refusal by class as Refusals does and also keeps the release it was for: the apply pipeline's
// Record. The connector wiring builds it and sets Observer.Releases to Releases.List.
type Recording struct {
	*Refusals
	*Releases
}

var (
	_ apply.Recorder        = Recording{}
	_ apply.ReleaseRecorder = Recording{}
)

// NewRecording joins the refusal counts and the refused release list into one apply.Recorder.
func NewRecording(refusals *Refusals, releases *Releases) Recording {
	return Recording{Refusals: refusals, Releases: releases}
}
