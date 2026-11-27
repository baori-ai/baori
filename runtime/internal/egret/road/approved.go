package road

import (
	"context"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// ApprovedOptions is what the approved-releases route needs: the policy store whose digest each reply names, the
// approved releases, the pulled store it shares with the pull and rollback routes, the clock and the per-caller
// limiter.
type ApprovedOptions struct {
	Policies chain.PolicyStore
	Approved seams.ApprovedReleases
	Pulled   *Pulled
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
	if o.Pulled == nil {
		o.Pulled = &Pulled{}
	}
	h := approvedHandler{base: base{policies: o.Policies, now: o.Now}, o: o}
	return mounted(chain.ApprovedRoute(), o.Limiter, o.Now, h)
}

// approvedRelease is one release of the answer.
type approvedRelease struct {
	ReleaseDigest string `json:"release_digest"`
	ApprovedAt    string `json:"approved_at"`
	Serving       bool   `json:"serving"`
	// PulledAt and PullRequestDigest mark a pulled release: when, and the digest of the signed pull.
	PulledAt          string `json:"pulled_at,omitempty"`
	PullRequestDigest string `json:"pull_request_digest,omitempty"`
}

// ServeHTTP answers the last five releases approved for the environment, newest first: digest, approval time and
// whether it is serving, and the pulled mark of a pulled one. An unknown, an empty and a malformed environment get
// the same empty answer, so the route tells nobody which environments exist.
func (h approvedHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.ApprovedRoute()
	releases := []approvedRelease{}
	if environment, ok := route.Environment(r); ok {
		var err error
		if releases, err = h.listed(r.Context(), environment); err != nil {
			h.refuse(w, route, chain.CodeStateNotWritable)
			return
		}
	}
	h.answer(w, http.StatusOK, map[string]any{"releases": releases})
}

// listed gives the last five releases approved for an environment with their pulled marks.
func (h approvedHandler) listed(ctx context.Context, environment string) ([]approvedRelease, error) {
	held, err := h.o.Approved.Last(ctx, environment, rollbackChoices)
	if err != nil {
		return nil, err
	}
	releases := []approvedRelease{}
	for _, one := range held {
		listed := approvedRelease{
			ReleaseDigest: one.Digest, ApprovedAt: one.ApprovedAt.UTC().Format(time.RFC3339), Serving: one.Serving,
		}
		mark, pulled, err := h.o.Pulled.Of(environment, one.Digest)
		if err != nil {
			return nil, err
		}
		if pulled {
			listed.PulledAt, listed.PullRequestDigest = mark.PulledAt.UTC().Format(time.RFC3339), mark.RequestDigest
		}
		releases = append(releases, listed)
	}
	return releases, nil
}
