// Package observe builds the connector's observed state from the guard (Egret build-brief section 36): the runs,
// approvals asked and answered and guard blocks read from the guard's own API as numbers alone, the refusal counts by
// class with the last refusal's reason code and correlation id, when Egret last saw the connector, and the config and
// policy versions last applied. It also logs every refusal with its code and correlation id and serves the same
// numbers on the connector's loopback health endpoint. Since observed-state 1.1.0 it also counts release, policy and
// approval refusals, and carries the trust policy summary, the last build and builder counters, and the result of the
// checks re-run from the built image, each read from an optional provider. No secret value and no content name is in
// any of them.
package observe

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	roadseams "github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// FailureGuard is the failure code an observed state carries when the guard's API did not answer.
const FailureGuard = "guard-unreachable"

// Refusals counts what the connector refused by class, keeps the last refusal, and logs each one with its reason code
// and a fresh correlation id.
type Refusals struct {
	mu     sync.Mutex
	counts egret.Refusals
	last   *egret.LastRefusal
	clock  seams.Clock
	log    io.Writer
	id     func() string
}

// NewRefusals returns an empty recorder over a clock, the log the lines go to, and a correlation id source; a nil
// source draws random ids.
func NewRefusals(clock seams.Clock, log io.Writer, id func() string) *Refusals {
	if id == nil {
		id = randomID
	}
	return &Refusals{clock: clock, log: log, id: id}
}

// Refused counts one refusal under its class, keeps it as the last refusal, and logs it.
func (r *Refusals) Refused(class, code string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch class {
	case apply.ClassSignature:
		r.counts.Signature++
	case apply.ClassAction:
		r.counts.Action++
	case apply.ClassReplay:
		r.counts.Replay++
	case apply.ClassRelease:
		r.counts.Release++
	case apply.ClassPolicy:
		r.counts.Policy++
	case apply.ClassApproval:
		r.counts.Approval++
	default:
		r.counts.Document++
	}
	correlation := r.id()
	r.last = &egret.LastRefusal{Code: code, CorrelationID: correlation, At: r.clock.Now().Unix()}
	_, _ = fmt.Fprintf(r.log, "connector: refused class=%s code=%s correlation=%s\n", class, code, correlation)
}

// RefusedReply counts a refused sync: a signature code, such as jws-refused from an Egret that accepts DSSE alone,
// under Signature, a replay or older code under Replay, and any other, such as another contract version, under
// Document.
func (r *Refusals) RefusedReply(err error) {
	code := egret.ErrShape.Code
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		code = refusal.Code
	}
	r.Refused(apply.ClassOf(code), code)
}

// Read gives the counts and the last refusal.
func (r *Refusals) Read() (egret.Refusals, *egret.LastRefusal) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last == nil {
		return r.counts, nil
	}
	last := *r.last
	return r.counts, &last
}

// Counts are the guard's numbers the observed state carries.
type Counts struct {
	Runs              int
	ApprovalsAsked    int
	ApprovalsAnswered int
	GuardBlocks       int
}

// Guard gives the guard's numbers.
type Guard interface {
	Counts(ctx context.Context) (Counts, error)
}

// Observer builds each observed state over the guard, the refusal recorder and the desired state last applied, and
// keeps the latest for the health endpoint. Policy, Build and Live are optional providers of the observed-state 1.1.0
// parts: the trust policy in force, the last build with the builder counters, and the checks re-run from the built
// image. A nil provider, or one that gives nil, leaves its part out. The connector wiring always binds all three.
type Observer struct {
	Guard    Guard
	Refusals *Refusals
	Current  func() egret.DesiredState
	Policy   func(ctx context.Context) *egret.PolicySummary
	Build    func(ctx context.Context) (*egret.BuildState, *egret.BuilderCounts)
	Live     func(ctx context.Context) *egret.LiveResult
	// Road collects the blocks of the runtime road: limits, removals pending, fix-it, AI mark, test environments,
	// progress, statement and the refused C9 counts. A nil Road leaves them all out.
	Road roadseams.ObservedSources
	// Releases lists the releases the road refused, newest first, and Approvals the approvals the guard asked, by
	// agent, risk and roles. Each is optional: a nil lister adds nothing.
	Releases  func() []egret.RefusedRelease
	Approvals func(ctx context.Context) []egret.ApprovalDetail
	mu        sync.Mutex
	latest    egret.ObservedState
}

// Observe fills a base observed state with the guard's numbers, the refusals, the last seen time and the applied
// versions. A guard that does not answer leaves the numbers at zero and sets the guard-unreachable failure code.
func (o *Observer) Observe(ctx context.Context, base egret.ObservedState, lastSeen time.Time) egret.ObservedState {
	observed := base
	if counts, err := o.Guard.Counts(ctx); err != nil {
		observed.Failure = FailureGuard
	} else {
		observed.Runs, observed.GuardBlocks = counts.Runs, counts.GuardBlocks
		observed.ApprovalsAsked, observed.ApprovalsAnswered = counts.ApprovalsAsked, counts.ApprovalsAnswered
	}
	if o.Current != nil {
		current := o.Current()
		observed.ConfigVersion, observed.PolicyVersion = current.ConfigVersion, current.PolicyVersion
	}
	observed.Refusals, observed.LastRefusal = o.Refusals.Read()
	if !lastSeen.IsZero() {
		observed.LastSeen = lastSeen.Unix()
	}
	observed.ContractVersion = egret.ContractVersion
	observed = o.chainParts(ctx, observed)
	o.mu.Lock()
	o.latest = observed
	o.mu.Unlock()
	return observed
}

// chainParts fills the observed-state 1.1.0 parts from the providers that are bound.
func (o *Observer) chainParts(ctx context.Context, base egret.ObservedState) egret.ObservedState {
	observed := base
	if o.Policy != nil {
		observed.TrustPolicy = o.Policy(ctx)
	}
	if o.Build != nil {
		observed.Build, observed.Builder = o.Build(ctx)
	}
	if o.Live != nil {
		observed.VerifiedWhenLive = o.Live(ctx)
	}
	if o.Road != nil {
		observed.RoadBlocks = roadseams.BlocksOf(ctx, o.Road)
	}
	if o.Releases != nil {
		observed.RefusedReleases = o.Releases()
	}
	if o.Approvals != nil {
		observed.Approvals = o.Approvals(ctx)
	}
	return observed
}

// HealthBody is what the health endpoint answers: the health code, when Egret last saw the connector, the refusal
// counts and the last refusal.
type HealthBody struct {
	Health      string             `json:"health"`
	LastSeen    int64              `json:"last_seen"`
	Refusals    egret.Refusals     `json:"refusals"`
	LastRefusal *egret.LastRefusal `json:"last_refusal,omitempty"`
}

// ServeHTTP answers the health endpoint from the latest observed state.
func (o *Observer) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	o.mu.Lock()
	latest := o.latest
	o.mu.Unlock()
	body := HealthBody{Health: latest.Health, LastSeen: latest.LastSeen, Refusals: latest.Refusals}
	body.LastRefusal = latest.LastRefusal
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func randomID() string {
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}
