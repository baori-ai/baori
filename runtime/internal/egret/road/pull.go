package road

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// PullOptions is what the pull route needs: the policy store whose digest each reply names, the policy signers, the
// approved releases, the pulled store it shares with the rollback and approved routes, the audit log, the environment
// this server serves, the clock and the per-caller limiter.
type PullOptions struct {
	Policies    chain.PolicyStore
	Signers     seams.PolicySigners
	Approved    seams.ApprovedReleases
	Pulled      *Pulled
	Audit       *chain.AuditLog
	Environment string
	Now         seams.Now
	Limiter     *chain.Limiter
	// Tell gives a pull to the guards that hold runs of the release; nil when this server has none. It is asked again
	// by the same request sent again, so telling one twice changes nothing.
	Tell func(ctx context.Context, environment, digest, person string) error
}

type pullHandler struct {
	base
	o PullOptions
}

// NewPullHandler is the pull route (FR-18), behind its limiter and 64 KiB body limit. Mount it on chain.PullPattern.
func NewPullHandler(o PullOptions) http.Handler {
	if o.Pulled == nil {
		o.Pulled = &Pulled{}
	}
	h := pullHandler{base: base{policies: o.Policies, now: o.Now}, o: o}
	return mounted(chain.PullRoute(), o.Limiter, o.Now, h)
}

// pull is one verified pull request: the document, its digest and who signed it.
type pull struct {
	request contract.PullRequest
	digest  string
	signed  seams.SignedBy
}

// ServeHTTP checks, in this order: the path digest (pull-unknown-release), the media type, the bundle (bad-bundle), a
// signature by a presence key of a person in the current policy (a test key, CI or any other signer is
// pull-not-person), the request's shape and its release the path's (bad-bundle), its expiry (pull-expired), its policy
// digest the one in force (pull-policy-changed), and its environment the one served. A release pulled before answers
// 200 with its first mark, as pulled is final. Otherwise the release must be among the last five approved
// (pull-unknown-release), not serving (pull-serving-release), and the release serving now the one the request names
// (pull-not-serving); it is marked pulled and audited: 201. A pull a guard could not be told of answers
// state-not-writable, and the same request sent again tells it.
func (h pullHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.PullRoute()
	digest, ok := route.Digest(r)
	if !ok {
		h.refuse(w, route, chain.CodePullUnknownRelease)
		return
	}
	if !mediaIs(r.Header.Get("Content-Type"), bundleType) {
		h.refuse(w, route, chain.CodeWrongMediaType)
		return
	}
	verified, code := h.request(r, digest)
	if code != "" {
		h.refuse(w, route, code)
		return
	}
	environment := verified.request.Environment
	if mark, held, err := h.o.Pulled.Of(environment, digest); err != nil || held {
		err = errors.Join(err, h.tell(r.Context(), environment, digest, verified))
		h.answerPulled(w, route, environment, digest, mark, err, false)
		return
	}
	if code := h.pullable(r.Context(), verified.request); code != "" {
		h.refuse(w, route, code)
		return
	}
	mark, fresh, err := h.o.Pulled.Mark(environment, digest, PulledMark{PulledAt: h.now(), RequestDigest: verified.digest})
	if fresh {
		audited(h.o.Audit, h.now, eventPullAccepted, verified.signed, verified.digest)
	}
	err = errors.Join(err, h.tell(r.Context(), environment, digest, verified))
	h.answerPulled(w, route, environment, digest, mark, err, fresh)
}

func (h pullHandler) tell(ctx context.Context, environment, digest string, verified pull) error {
	if h.o.Tell == nil {
		return nil
	}
	return h.o.Tell(ctx, environment, digest, strings.Join(verified.signed.Persons, ", "))
}

// answerPulled answers a pulled release: 201 when this request pulled it, 200 with already_pulled when it was pulled
// before, and state-not-writable when the store failed.
func (h pullHandler) answerPulled(w http.ResponseWriter, route chain.Route, environment, digest string,
	mark PulledMark, err error, fresh bool,
) {
	if err != nil {
		h.refuse(w, route, chain.CodeStateNotWritable)
		return
	}
	body := map[string]any{
		keyEnvironment: environment, keyRelease: digest,
		"pulled_at": mark.PulledAt.UTC().Format(time.RFC3339), "pull_request_digest": mark.RequestDigest,
	}
	if !fresh {
		body["already_pulled"] = true
		h.answer(w, http.StatusOK, body)
		return
	}
	h.answer(w, http.StatusCreated, body)
}

// pullable gives the refusal for a release that may not be pulled: pull-not-serving when the release serving now is
// not the one the person saw when signing, pull-unknown-release when it is not among the last five approved for the
// environment, pull-serving-release when it serves now.
func (h pullHandler) pullable(ctx context.Context, request contract.PullRequest) string {
	digest := string(request.ReleaseDigest)
	releases, err := h.o.Approved.Last(ctx, request.Environment, rollbackChoices)
	if err != nil {
		return chain.CodeStateNotWritable
	}
	named, serving := find(releases, digest)
	switch {
	case named == nil:
		return chain.CodePullUnknownRelease
	case named.Serving:
		return chain.CodePullServingRelease
	case serving == nil || serving.Digest != string(request.ServingReleaseDigest):
		return chain.CodePullNotServing
	}
	return ""
}

// request reads and verifies the pull request, or gives the refusal code.
func (h pullHandler) request(r *http.Request, digest string) (pull, string) {
	bundle, code := readBody(r)
	if code != "" {
		return pull{}, code
	}
	payload, ok := signedPayload(bundle, dsse.PayloadTypePullRequest)
	if !ok {
		return pull{}, chain.CodeBadBundle
	}
	signed, err := h.o.Signers(r.Context(), bundle, dsse.PayloadTypePullRequest)
	if err != nil {
		return pull{}, signerCode(err, chain.CodePullNotPerson)
	}
	if signed.Kind != seams.SignerPerson {
		return pull{}, chain.CodePullNotPerson
	}
	var request contract.PullRequest
	if !shaped("pull-request", "", payload) || !Strict(payload, &request) || string(request.ReleaseDigest) != digest {
		return pull{}, chain.CodeBadBundle
	}
	if code := h.checked(request, signed); code != "" {
		return pull{}, code
	}
	return pull{request: request, digest: requestDigest(payload), signed: signed}, ""
}

// checked refuses an expired request (pull-expired), one signed under another policy than the one in force
// (pull-policy-changed) and one for an environment this server does not serve (pull-unknown-release).
func (h pullHandler) checked(request contract.PullRequest, signed seams.SignedBy) string {
	switch {
	case !InWindow(request.IssuedAt, request.ExpiresAt, h.now()):
		return chain.CodePullExpired
	case string(request.PolicyDigest) != signed.PolicyDigest:
		return chain.CodePullPolicyChanged
	case h.o.Environment != "" && request.Environment != h.o.Environment:
		return chain.CodePullUnknownRelease
	}
	return ""
}
