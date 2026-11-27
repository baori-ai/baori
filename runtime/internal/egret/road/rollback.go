package road

import (
	"context"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The rollback rules: the request names one of the last five releases approved for the environment, and its
// sequence is the single-use rollback counter of the environment.
const (
	rollbackChoices = 5
	streamRollback  = "rollback"
)

// Rerunner runs a release that ran before again, with no rebuild and no page; *apply.Runner is the one the connector
// binds. It gives false when the server no longer holds what that release ran.
type Rerunner interface {
	Rerun(ctx context.Context, environment, releaseDigest string) (seams.Outcome, bool)
}

// RollbackOptions is what the rollback route needs: the policy store whose digest each reply names, the policy
// signers, the approved releases, the rerunner, the road's sequences, the pulled store it shares with the pull and
// approved routes, the progress it reports, the audit log, the environment this server serves, the clock and the
// per-caller limiter.
type RollbackOptions struct {
	Policies    chain.PolicyStore
	Signers     seams.PolicySigners
	Approved    seams.ApprovedReleases
	Rerun       Rerunner
	Sequences   *Sequences
	Pulled      *Pulled
	Progress    *Progress
	Audit       *chain.AuditLog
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
	if o.Pulled == nil {
		o.Pulled = &Pulled{}
	}
	h := rollbackHandler{base: base{policies: o.Policies, now: o.Now}, o: o}
	return mounted(chain.RollbackRoute(), o.Limiter, o.Now, h)
}

// rollback is one verified rollback request: the document, its digest and who signed it.
type rollback struct {
	request contract.RollbackRequest
	digest  string
	signed  seams.SignedBy
}

// ServeHTTP checks, in this order: the path environment, the media type, the bundle (bad-bundle), a signature by a
// presence key of a person in the current policy (a test key, CI or any other signer is rollback-not-person), the
// request's shape and environment (bad-bundle), its expiry (rollback-expired), its policy digest the one in force
// (rollback-policy-changed), its serving release the one serving now (rollback-not-serving), a target never pulled
// (rollback-target-pulled), and a target among the last five releases approved for the environment and older than the
// one serving (rollback-not-approved). A target already serving answers 200 already running and changes nothing.
// Otherwise the sequence must be strictly above the last rollback's (rollback-old-sequence), and the target runs
// again with no rebuild: 200 when it is live.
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
	verified, code := h.request(r, environment)
	if code != "" {
		h.refuse(w, route, code)
		return
	}
	target, serving, code := h.target(r.Context(), environment, verified.request)
	if code != "" {
		h.refuse(w, route, code)
		return
	}
	body := map[string]any{keyEnvironment: environment, keyRelease: target}
	if serving {
		body["already_running"] = true
		h.answer(w, http.StatusOK, body)
		return
	}
	if code := h.take(environment, verified.request.Sequence); code != "" {
		h.refuse(w, route, code)
		return
	}
	h.run(w, r, route, verified, body)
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
func (h rollbackHandler) run(w http.ResponseWriter, r *http.Request, route chain.Route, verified rollback,
	body map[string]any,
) {
	environment, target := verified.request.Environment, string(verified.request.TargetReleaseDigest)
	outcome, held := h.o.Rerun.Rerun(r.Context(), environment, target)
	if !held {
		h.refuse(w, route, chain.CodeRollbackNotApproved)
		return
	}
	audited(h.o.Audit, h.now, eventRollbackAccepted, verified.signed, verified.digest)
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
func (h rollbackHandler) request(r *http.Request, environment string) (rollback, string) {
	bundle, code := readBody(r)
	if code != "" {
		return rollback{}, code
	}
	payload, ok := signedPayload(bundle, dsse.PayloadTypeRollbackRequest)
	if !ok {
		return rollback{}, chain.CodeBadBundle
	}
	signed, err := h.o.Signers(r.Context(), bundle, dsse.PayloadTypeRollbackRequest)
	if err != nil {
		return rollback{}, signerCode(err, chain.CodeRollbackNotPerson)
	}
	if signed.Kind != seams.SignerPerson {
		return rollback{}, chain.CodeRollbackNotPerson
	}
	var request contract.RollbackRequest
	if !shaped("rollback-request", "", payload) || !strict(payload, &request) || request.Environment != environment {
		return rollback{}, chain.CodeBadBundle
	}
	switch {
	case !inWindow(request.IssuedAt, request.ExpiresAt, h.now()):
		return rollback{}, chain.CodeRollbackExpired
	case string(request.PolicyDigest) != signed.PolicyDigest:
		return rollback{}, chain.CodeRollbackPolicyChanged
	}
	return rollback{request: request, digest: requestDigest(payload), signed: signed}, ""
}

// target checks the request against the releases: rollback-not-serving when the release serving now is not the one
// the person saw, rollback-target-pulled when the target was pulled, and rollback-not-approved when it is not among
// the last five approved or not older than the one serving, since a rollback never goes forward. It gives the target
// and whether it is already serving.
func (h rollbackHandler) target(ctx context.Context, environment string, request contract.RollbackRequest) (string,
	bool, string,
) {
	digest := string(request.TargetReleaseDigest)
	releases, err := h.o.Approved.Last(ctx, environment, rollbackChoices)
	if err != nil {
		return "", false, chain.CodeStateNotWritable
	}
	named, serving := find(releases, digest)
	if serving == nil || serving.Digest != string(request.ServingReleaseDigest) {
		return "", false, chain.CodeRollbackNotServing
	}
	if _, pulled, err := h.o.Pulled.Of(environment, digest); err != nil || pulled {
		return "", false, pulledCode(err)
	}
	switch {
	case named == nil:
		return "", false, chain.CodeRollbackNotApproved
	case named.Serving:
		return digest, true, ""
	case named.Sequence >= serving.Sequence:
		return "", false, chain.CodeRollbackNotApproved
	}
	return digest, false, ""
}

// find gives the release of a digest and the one serving among releases, each nil when absent.
func find(releases []seams.ApprovedRelease, digest string) (named, serving *seams.ApprovedRelease) {
	for i := range releases {
		if releases[i].Digest == digest {
			named = &releases[i]
		}
		if releases[i].Serving {
			serving = &releases[i]
		}
	}
	return named, serving
}

// pulledCode is the refusal of a pulled-store lookup that stopped a rollback: state-not-writable on an error,
// rollback-target-pulled otherwise.
func pulledCode(err error) string {
	if err != nil {
		return chain.CodeStateNotWritable
	}
	return chain.CodeRollbackTargetPulled
}
