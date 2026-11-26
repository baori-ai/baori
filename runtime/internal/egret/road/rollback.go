package road

import (
	"context"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The rollback rules: the request lives five minutes either side of the server clock, and names one of the last five
// releases approved for the environment.
const (
	rollbackWindow  = 5 * time.Minute
	rollbackChoices = 5
	streamRollback  = "rollback"
)

// Rerunner runs a release that ran before again, with no rebuild and no page; *apply.Runner is the one the connector
// binds. It gives false when the server no longer holds what that release ran.
type Rerunner interface {
	Rerun(ctx context.Context, environment, releaseDigest string) (seams.Outcome, bool)
}

// RollbackOptions is what the rollback route needs: the policy store whose digest each reply names, the policy
// signers, the approved releases, the rerunner, the road's sequences, the progress it reports, the environment this
// server serves, the clock and the per-caller limiter.
type RollbackOptions struct {
	Policies    chain.PolicyStore
	Signers     seams.PolicySigners
	Approved    seams.ApprovedReleases
	Rerun       Rerunner
	Sequences   *Sequences
	Progress    *Progress
	Environment string
	Now         seams.Now
	Limiter     *chain.Limiter
}

type rollbackHandler struct {
	base
	o RollbackOptions
}

// NewRollbackHandler is the rollback route (FR-27), behind its limiter and 64 KiB body limit. Mount it on
// chain.RollbackPattern.
func NewRollbackHandler(o RollbackOptions) http.Handler {
	if o.Sequences == nil {
		o.Sequences = &Sequences{}
	}
	h := rollbackHandler{base: base{policies: o.Policies, now: o.Now}, o: o}
	return mounted(chain.RollbackRoute(), o.Limiter, o.Now, h)
}

// ServeHTTP checks, in this order: the path environment, the media type, the bundle (bad-bundle), a signature by a
// presence key of a person in the current policy (a test key, CI or any other signer is rollback-not-person), the
// request's shape and environment (bad-bundle), its issued_at within five minutes of the server clock
// (rollback-stale), its policy digest the one in force (rollback-policy-changed), and a target among the last five
// releases approved for the environment and older than the one serving (rollback-not-approved). A target already
// serving answers 200 already running and changes nothing. Otherwise the sequence must be strictly above the last
// rollback's (rollback-old-sequence), and the target runs again with no rebuild: 200 when it is live.
func (h rollbackHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.RollbackRoute()
	environment, ok := route.Environment(r)
	if !ok || (h.o.Environment != "" && environment != h.o.Environment) {
		h.refuse(w, route, chain.CodeRollbackNotApproved)
		return
	}
	if !mediaIs(r.Header.Get("Content-Type"), bundleType) {
		h.refuse(w, route, chain.CodeWrongMediaType)
		return
	}
	request, code := h.request(r, environment)
	if code != "" {
		h.refuse(w, route, code)
		return
	}
	target, serving, code := h.target(r.Context(), environment, string(request.TargetReleaseDigest))
	if code != "" {
		h.refuse(w, route, code)
		return
	}
	body := map[string]any{keyEnvironment: environment, "release_digest": target}
	if serving {
		body["already_running"] = true
		h.answer(w, http.StatusOK, body)
		return
	}
	if code := h.take(environment, request.Sequence); code != "" {
		h.refuse(w, route, code)
		return
	}
	h.run(w, r, route, environment, target, body)
}

// take takes the request's sequence: rollback-old-sequence when it is not above the last rollback's.
func (h rollbackHandler) take(environment string, sequence int64) string {
	taken, err := h.o.Sequences.Take(streamRollback, environment, sequence)
	switch {
	case err != nil:
		return chain.CodeStateNotWritable
	case !taken:
		return chain.CodeRollbackOldSequence
	}
	return ""
}

// run runs the target again and answers what happened.
func (h rollbackHandler) run(w http.ResponseWriter, r *http.Request, route chain.Route, environment, target string,
	body map[string]any,
) {
	outcome, held := h.o.Rerun.Rerun(r.Context(), environment, target)
	if !held {
		h.refuse(w, route, chain.CodeRollbackNotApproved)
		return
	}
	h.o.Progress.Set(environment, target, outcome.Stage)
	body["stage"] = outcome.Stage
	if outcome.Code != "" {
		body["code"] = outcome.Code
		body["sentence"] = chain.Sentence(outcome.Code)
		h.answer(w, http.StatusConflict, body)
		return
	}
	h.answer(w, http.StatusOK, body)
}

// request reads and verifies the rollback request, or gives the refusal code.
func (h rollbackHandler) request(r *http.Request, environment string) (contract.RollbackRequest, string) {
	bundle, code := readBody(r)
	if code != "" {
		return contract.RollbackRequest{}, code
	}
	payload, ok := signedPayload(bundle, dsse.PayloadTypeRollbackRequest)
	if !ok {
		return contract.RollbackRequest{}, chain.CodeBadBundle
	}
	signed, err := h.o.Signers(r.Context(), bundle, dsse.PayloadTypeRollbackRequest)
	if err != nil {
		return contract.RollbackRequest{}, signerCode(err, chain.CodeRollbackNotPerson)
	}
	if signed.Kind != seams.SignerPerson {
		return contract.RollbackRequest{}, chain.CodeRollbackNotPerson
	}
	var request contract.RollbackRequest
	if !shaped("rollback-request", "", payload) || !strict(payload, &request) || request.Environment != environment {
		return contract.RollbackRequest{}, chain.CodeBadBundle
	}
	return request, h.timely(request, signed)
}

// timely refuses a request issued more than five minutes from the server clock (rollback-stale) or signed under
// another policy than the one in force (rollback-policy-changed).
func (h rollbackHandler) timely(request contract.RollbackRequest, signed seams.SignedBy) string {
	issued, err := time.Parse(time.RFC3339Nano, string(request.IssuedAt))
	if now := h.now(); err != nil || issued.Before(now.Add(-rollbackWindow)) || issued.After(now.Add(rollbackWindow)) {
		return chain.CodeRollbackStale
	}
	if string(request.PolicyDigest) != signed.PolicyDigest {
		return chain.CodeRollbackPolicyChanged
	}
	return ""
}

// target finds the named release among the last five approved for the environment: whether it is already serving, or
// rollback-not-approved when it is not among them or not older than the one serving, since a rollback never goes
// forward.
func (h rollbackHandler) target(ctx context.Context, environment, digest string) (string, bool, string) {
	releases, err := h.o.Approved.Last(ctx, environment, rollbackChoices)
	if err != nil {
		return "", false, chain.CodeStateNotWritable
	}
	var named, serving *seams.ApprovedRelease
	for i := range releases {
		if releases[i].Digest == digest {
			named = &releases[i]
		}
		if releases[i].Serving {
			serving = &releases[i]
		}
	}
	switch {
	case named == nil:
		return "", false, chain.CodeRollbackNotApproved
	case named.Serving:
		return digest, true, ""
	case serving != nil && named.Sequence >= serving.Sequence:
		return "", false, chain.CodeRollbackNotApproved
	}
	return digest, false, ""
}

// ApprovedOptions is what the approved-releases route needs: the policy store whose digest each reply names, the
// approved releases, the clock and the per-caller limiter.
type ApprovedOptions struct {
	Policies chain.PolicyStore
	Approved seams.ApprovedReleases
	Now      seams.Now
	Limiter  *chain.Limiter
}

type approvedHandler struct {
	base
	o ApprovedOptions
}

// NewApprovedHandler is GET /_baori/v1/environments/{environment}/approved (FR-27): the releases a rollback may name.
// Mount it on chain.ApprovedPattern.
func NewApprovedHandler(o ApprovedOptions) http.Handler {
	h := approvedHandler{base: base{policies: o.Policies, now: o.Now}, o: o}
	return mounted(chain.ApprovedRoute(), o.Limiter, o.Now, h)
}

// approvedRelease is one release of the answer.
type approvedRelease struct {
	ReleaseDigest string `json:"release_digest"`
	ApprovedAt    string `json:"approved_at"`
	Serving       bool   `json:"serving"`
}

// ServeHTTP answers the last five releases approved for the environment, newest first: digest, approval time and
// whether it is serving. An unknown, an empty and a malformed environment get the same empty answer, so the route
// tells nobody which environments exist.
func (h approvedHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.ApprovedRoute()
	releases := []approvedRelease{}
	if environment, ok := route.Environment(r); ok {
		held, err := h.o.Approved.Last(r.Context(), environment, rollbackChoices)
		if err != nil {
			h.refuse(w, route, chain.CodeStateNotWritable)
			return
		}
		for _, one := range held {
			releases = append(releases, approvedRelease{
				ReleaseDigest: one.Digest, ApprovedAt: one.ApprovedAt.UTC().Format(time.RFC3339), Serving: one.Serving,
			})
		}
	}
	h.answer(w, http.StatusOK, map[string]any{"releases": releases})
}
