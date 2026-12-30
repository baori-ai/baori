package road

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// desiredType is the media type of a desired upload.
const desiredType = "application/vnd.baori.desired-upload.v1+json"

// streamDesired is the sequence stream of desired states.
const streamDesired = "desired"

// DesiredOptions is what the desired route needs: the policy store whose digest each reply names, the policy signers,
// the runner every accepted upload is handed to, the road's sequences, the progress it reports, the environment this
// server serves, the clock and the per-caller limiter (nil is the route default).
type DesiredOptions struct {
	Policies    chain.PolicyStore
	Signers     seams.PolicySigners
	Runner      seams.DesiredRunner
	Sequences   *Sequences
	Progress    *Progress
	Environment string
	// Server is the id of this server, as the connector prints its fingerprint. A desired state for another server is
	// refused; a nil or empty one refuses every desired state, since the server cannot tell whose it is.
	Server func() string
	// Pulled is the pulled store the server's pull, rollback and approved routes share: a desired state naming a
	// pulled release is refused, as a pulled release never serves again. Nil keeps an empty one.
	Pulled *Pulled
	// Keyless is the keyless verifier factory a desired state sent with its Sigstore bundle is checked through
	// (road.Keyless over the root in force). Nil refuses every keyless desired state.
	Keyless func(keyless.Identity) gate.Keyless
	// Walls keep each environment's releases apart (I23 rule 4): a test environment over its daily quota or with
	// every slot busy is refused at once and never holds up production. Nil applies none.
	Walls *gate.Walls
	// Check is the mounting route's own check, run beside the server's and before the sequence. Nil is a plain server,
	// which refuses a desired state that names a location.
	Check   seams.DesiredCheck
	Now     seams.Now
	Limiter *chain.Limiter
}

// desiredHandler is PUT /_baori/v1/environments/{environment}/desired.
type desiredHandler struct {
	base
	o DesiredOptions
}

// NewDesiredHandler is the desired route (FR-24), behind its limiter and 1 MiB body limit. Mount it on
// chain.DesiredPattern.
func NewDesiredHandler(o DesiredOptions) http.Handler {
	if o.Sequences == nil {
		o.Sequences = &Sequences{}
	}
	if o.Pulled == nil {
		o.Pulled = &Pulled{}
	}
	h := desiredHandler{base: base{policies: o.Policies, now: o.Now}, o: o}
	return mounted(chain.DesiredRoute(), o.Limiter, o.Now, h)
}

// desiredBody is the desired-upload.json DesiredUpload component.
type desiredBody struct {
	Desired        json.RawMessage `json:"desired"`
	DesiredBundle  *string         `json:"desired_bundle,omitempty"`
	ReleaseBundle  string          `json:"release_bundle"`
	ApprovalBundle *string         `json:"approval_bundle,omitempty"`
}

// ServeHTTP checks, in this order and before anything is stored: the path environment, the media type, the body's
// shape, the desired state's signature under a key of the current policy (desired-outside-policy), its closed shape
// (a body carrying company_state is bad-bundle), that it names the path environment and this server
// (desired-other-environment, desired-other-server), the location or the mounting route's own check, that its release
// was not pulled (desired-release-pulled), and a sequence strictly above the last for the environment
// (desired-old-sequence). Then the plan limits apply, progress reads received, and the upload goes to the runner. A
// live run answers 201, a production release waiting for its Go live confirmation 202, and a refused run 409 with the
// runner's code.
func (h desiredHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.DesiredRoute()
	environment, ok := route.Environment(r)
	if !ok || (h.o.Environment != "" && environment != h.o.Environment) {
		h.refuse(w, route, chain.CodeDesiredOtherEnvironment)
		return
	}
	if !mediaIs(r.Header.Get("Content-Type"), desiredType) {
		h.refuse(w, route, chain.CodeWrongMediaType)
		return
	}
	up, code := h.upload(r, environment)
	if code != "" {
		h.refuseDesired(w, route, code)
		return
	}
	if code := h.admitted(environment, up); code != "" {
		h.refuse(w, route, code)
		return
	}
	if err := gate.CheckLimits(up.Signed.Policy, environment); err != nil {
		h.refuseErr(w, route, err)
		return
	}
	leave, ok := h.entered(w, up.Signed.Policy, environment)
	if !ok {
		return
	}
	defer leave()
	digest := up.Desired.ReleaseDigest
	h.o.Progress.Set(environment, digest, seams.StageReceived)
	up.ReceivedAt = h.now()
	outcome := h.o.Runner.Run(r.Context(), up)
	h.o.Progress.Record(environment, digest, outcome)
	h.answerOutcome(w, environment, digest, outcome)
}

// admitted refuses a desired state naming a release pulled from the environment (desired-release-pulled), then takes
// its sequence, refusing one not above the last (desired-old-sequence). A store that cannot be read or written is
// state-not-writable.
func (h desiredHandler) admitted(environment string, up seams.DesiredUpload) string {
	_, pulled, err := h.o.Pulled.Of(environment, up.Desired.ReleaseDigest)
	switch {
	case err != nil:
		return chain.CodeStateNotWritable
	case pulled:
		return chain.CodeDesiredReleasePulled
	}
	taken, err := h.o.Sequences.Take(streamDesired, environment, up.Desired.Sequence)
	switch {
	case err != nil:
		return chain.CodeStateNotWritable
	case !taken:
		return chain.CodeDesiredOldSequence
	}
	return ""
}

// upload reads and verifies the body into the upload the runner takes, or gives the refusal code.
func (h desiredHandler) upload(r *http.Request, environment string) (seams.DesiredUpload, string) {
	raw, code := readBody(r)
	if code != "" {
		return seams.DesiredUpload{}, code
	}
	var body desiredBody
	if !shaped("desired-upload", "DesiredUpload", raw) || !Strict(raw, &body) {
		return seams.DesiredUpload{}, chain.CodeBadBundle
	}
	release, approval, ok := body.bundles()
	bundle := bundleOf(body.Desired)
	payload, payloadOK := signedPayload(bundle, dsse.PayloadTypeC9DesiredState)
	if !ok || !payloadOK {
		return seams.DesiredUpload{}, chain.CodeBadBundle
	}
	signed, code := h.signedBy(r, body, bundle, payload, environment)
	if code != "" {
		return seams.DesiredUpload{}, code
	}
	var desired egret.DesiredState
	if !Strict(payload, &desired) {
		return seams.DesiredUpload{}, chain.CodeBadBundle
	}
	if code := h.names(r.Context(), desired, environment); code != "" {
		return seams.DesiredUpload{}, code
	}
	return seams.DesiredUpload{
		Environment: environment, Envelope: slices.Clone([]byte(body.Desired)), Desired: desired,
		ReleaseBundle: release, ApprovalBundle: approval, Signed: signed,
	}, ""
}

// signedBy is who signed the desired state: the keyless CI identity its Sigstore bundle verifies under when one was
// sent beside it, else the keys of the current policy whose signatures on the envelope verify.
func (h desiredHandler) signedBy(r *http.Request, body desiredBody, bundle, payload []byte, environment string,
) (seams.SignedBy, string) {
	if body.DesiredBundle != nil {
		raw, ok := decode64(*body.DesiredBundle)
		if !ok {
			return seams.SignedBy{}, chain.CodeBadBundle
		}
		return h.keylessSigned(raw, payload, environment)
	}
	signed, err := h.o.Signers(r.Context(), bundle, dsse.PayloadTypeC9DesiredState)
	if err != nil {
		return seams.SignedBy{}, signerCode(err, chain.CodeDesiredOutsidePolicy)
	}
	return signed, ""
}

// names gives the refusal of a desired state that names another environment or another server than this one, or
// nothing when it names both and the mounting route's own check has nothing against it. A server that does not know its
// own id takes none. A route with no check of its own is a plain server's, which refuses a desired state for a location
// gate (desired-other-location).
func (h desiredHandler) names(ctx context.Context, desired egret.DesiredState, environment string) string {
	if desired.Environment != environment {
		return chain.CodeDesiredOtherEnvironment
	}
	if h.o.Server == nil || desired.Server == "" || desired.Server != h.o.Server() {
		return chain.CodeDesiredOtherServer
	}
	if h.o.Check != nil {
		return h.o.Check(ctx, desired)
	}
	if desired.Location != "" {
		return chain.CodeDesiredOtherLocation
	}
	return ""
}

// bundles decodes the release bundle and, when sent, the approval bundle from standard base64.
func (b desiredBody) bundles() ([]byte, []byte, bool) {
	release, ok := decode64(b.ReleaseBundle)
	if b.ApprovalBundle == nil {
		return release, nil, ok
	}
	approval, approvalOK := decode64(*b.ApprovalBundle)
	return release, approval, ok && approvalOK
}

// signerCode is the code a signer refusal answers: the route's own code for a signature outside the policy or no
// policy at all, signer-not-trusted for a key Egret signs gate requests with, and state-not-writable when the policy in
// force could not be read.
func signerCode(err error, outside string) string {
	if errors.Is(err, seams.ErrGateKey) {
		return chain.CodeSignerNotTrusted
	}
	var refusal egret.Refusal
	if !errors.As(err, &refusal) {
		return chain.CodeStateNotWritable
	}
	return outside
}

// entered takes a slot in the environment's walls, or answers 429 with the wall's code and its sentence, which names
// the environment and the next step.
func (h desiredHandler) entered(w http.ResponseWriter, policy contract.TrustPolicy, environment string) (func(), bool) {
	if h.o.Walls == nil {
		return func() {}, true
	}
	leave, err := h.o.Walls.Enter(policy, environment)
	var wall gate.WallError
	switch {
	case err == nil:
		return leave, true
	case errors.As(err, &wall):
		h.answer(w, http.StatusTooManyRequests, map[string]string{keyCode: wall.Code, keySentence: wall.Sentence()})
	default:
		h.refuse(w, chain.DesiredRoute(), chain.CodeStateNotWritable)
	}
	return nil, false
}

// answerOutcome answers what the runner did with the upload.
func (h desiredHandler) answerOutcome(w http.ResponseWriter, environment, digest string, outcome seams.Outcome) {
	body := map[string]any{keyEnvironment: environment, keyRelease: digest, "stage": outcome.Stage}
	switch {
	case outcome.Pending:
		body["pending"] = true
		body["code"] = outcome.Code
		body["sentence"] = chain.Sentence(outcome.Code)
		h.answer(w, http.StatusAccepted, body)
	case outcome.Code != "":
		body["code"] = outcome.Code
		body["sentence"] = chain.Sentence(outcome.Code)
		h.answer(w, http.StatusConflict, body)
	default:
		h.answer(w, http.StatusCreated, body)
	}
}

func decode64(text string) ([]byte, bool) {
	raw, err := base64.StdEncoding.DecodeString(text)
	return raw, err == nil && len(raw) > 0
}

// Progress is where each environment's latest release stands on the road: the progress block of observed state. The
// zero value is empty; a nil one records nothing.
type Progress struct {
	mu   sync.Mutex
	last map[string]egret.ObservedProgress
}

// ReleaseFailedCode is the code a failed release carries when the runner named none.
const ReleaseFailedCode = "release-failed"

// Set records the stage of an environment's release, replacing the environment's earlier one. A failed stage carries
// ReleaseFailedCode; Record keeps the runner's own code.
func (p *Progress) Set(environment, releaseDigest string, stage seams.Stage) {
	p.Record(environment, releaseDigest, seams.Outcome{Stage: stage})
}

// Record records where an outcome left an environment's release. A failed release carries the outcome's code, or
// ReleaseFailedCode when it has none, and any other stage carries no code.
func (p *Progress) Record(environment, releaseDigest string, outcome seams.Outcome) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last == nil {
		p.last = map[string]egret.ObservedProgress{}
	}
	row := egret.ObservedProgress{
		Environment: environment, ReleaseDigest: releaseDigest, Stage: string(outcome.Stage),
	}
	if outcome.Stage == seams.StageFailed {
		row.Code = outcome.Code
		if row.Code == "" {
			row.Code = ReleaseFailedCode
		}
	}
	p.last[environment] = row
}

// Blocks gives the progress of each environment, in environment order, for seams.ObservedSources.Progress.
func (p *Progress) Blocks() []egret.ObservedProgress {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]egret.ObservedProgress, 0, len(p.last))
	for _, one := range p.last {
		out = append(out, one)
	}
	slices.SortFunc(out, func(a, b egret.ObservedProgress) int {
		switch {
		case a.Environment < b.Environment:
			return -1
		case a.Environment > b.Environment:
			return 1
		}
		return 0
	})
	return out
}
