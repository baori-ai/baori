package location

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// DriverExecutor is the apply.Executor of the deploy route: Driver.Deploy is the only thing it runs. The route binds
// the driver built for one call and the attached environment, runs the pipeline and drops them again.
type DriverExecutor struct {
	mu     sync.Mutex
	ctx    context.Context //nolint:containedctx // the one call's context, bound only while that call runs
	driver drivers.Driver
	ref    drivers.EnvironmentRef
	code   string
	limit  *drivers.PinLimitError
	calls  int
}

// Apply checks the whole list first: an action other than pull, verify-image, start, replace, health and report is off
// the gate's list and nothing runs. The image actions are one Driver.Deploy of the pinned image, which checks its
// signature; health and report need nothing more. A failed Deploy is reported location-driver-failed, and an image the
// gate's key did not sign gate-image-key-wrong.
func (e *DriverExecutor) Apply(desired egret.DesiredState) []egret.Report {
	for _, action := range desired.Actions {
		if !imageAction(action) && action != egret.ActionHealth && action != egret.ActionReport {
			return []egret.Report{{Action: action, Code: egret.CodeActionOffList}}
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	var reports []egret.Report
	deployed := false
	for _, action := range desired.Actions {
		if imageAction(action) && !deployed {
			deployed = true
			if e.deploy(desired); e.code != "" {
				return append(reports, egret.Report{Action: action, Code: e.code})
			}
		}
		reports = append(reports, egret.Report{Action: action, Code: egret.CodeApplied})
	}
	return reports
}

// deploy calls Driver.Deploy with the image the desired state pins and keeps the code of a failure; nothing else of
// the driver's error is ever said.
func (e *DriverExecutor) deploy(desired egret.DesiredState) {
	e.calls++
	if e.driver == nil {
		e.code = chain.CodeLocationDriverFailed
		return
	}
	payload, err := base64.StdEncoding.DecodeString(desired.ImagePayload)
	if err == nil {
		_, err = e.driver.Deploy(e.ctx, e.ref, drivers.ImageRef{
			Repository: desired.Registry, Digest: desired.ImageDigest, Payload: payload,
			Signature: []byte(desired.ImageSignature),
		})
	}
	e.code = codeOf(err)
	if errors.Is(err, imagesig.ErrWrongKey) {
		e.code = chain.CodeGateImageKeyWrong
	}
	if errors.As(err, &e.limit) {
		e.code = chain.CodeGatePinLimit
	}
}

// bind sets the driver and environment of one call, or with a nil driver drops them; it gives the code of a Deploy that
// failed since the last bind.
func (e *DriverExecutor) bind(ctx context.Context, driver drivers.Driver, ref drivers.EnvironmentRef) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	code := e.code
	e.ctx, e.driver, e.ref, e.code = ctx, driver, ref, ""
	return code
}

func imageAction(action egret.Action) bool {
	return slices.Contains([]egret.Action{
		egret.ActionPull, egret.ActionVerifyImage, egret.ActionStart, egret.ActionReplace,
	}, action)
}

// unbind drops the driver and environment of a call and gives the code of a Deploy that failed.
func (e *DriverExecutor) unbind() string {
	return e.bind(context.Background(), nil, drivers.EnvironmentRef{})
}

// DeployOptions is what the deploy route needs: the location Options (DriverFor, Attached, Now), the gate's own apply
// pipeline (policy check, release gate, store, Dir the pinned rollback reads; its Executor is set to the route's
// DriverExecutor), the desired road over a runner and a check (road.NewDesiredHandler with that Runner and Check, its
// own Limiter and Sequences) and the release recorder the route's own refusals are listed in (observe.Recording). Dir
// is the connector folder the deploys done and each environment's last live release are kept in, so a restart keeps
// the repeat answers and the pinned rollback; empty takes the Dir of Attached when it is AttachedFiles, and with
// neither they are kept in memory only. NoImageKey says the gate has no key to check an image with, so every deploy
// is refused gate-image-key-missing before its sequence is taken or a driver is built.
type DeployOptions struct {
	Options
	Pipeline   *apply.Pipeline
	Road       func(seams.DesiredRunner, seams.DesiredCheck) http.Handler
	Releases   apply.ReleaseRecorder
	Dir        string
	NoImageKey bool
}

// deployHandler is PUT /_baori/v1/locations/{location}/environments/{environment}/desired.
type deployHandler struct {
	o      DeployOptions
	exec   *DriverExecutor
	runner *apply.Runner
	road   http.Handler
	serial sync.Mutex
	memo   memo
}

// NewDeployHandler is the gate deploy route (B28 8.7); mount it on chain.LocationDeployPattern. The body passes the
// whole desired road (signer, environment, server, pulled release, sequence) and the pipeline's policy check and
// release gate; then the attachment is read (location-environment-not-attached), the customer's role is assumed for
// this call (location-role-missing, location-role-refused) and Driver.Deploy runs. A failed Deploy deploys the
// environment's last live release again, the pinned rollback, and answers location-driver-failed; a rollback that
// fails too lists its release in refused_releases as location-driver-failed. A repeat of the release live now in that
// environment of that location answers 200 with the first outcome and deploys nothing. The attachment is read by
// location and environment, and an upload signed for another location, or for none, is refused desired-other-location
// before its sequence is taken and before a repeat is answered.
func NewDeployHandler(o DeployOptions) http.Handler {
	o.Options = defaults(o.Options)
	if files, ok := o.Attached.(*AttachedFiles); ok && o.Dir == "" {
		o.Dir = files.Dir
	}
	h := &deployHandler{o: o, exec: &DriverExecutor{}, memo: memo{dir: o.Dir, kept: map[string]live{}}}
	o.Pipeline.Executor = h.exec
	h.runner = o.Pipeline.Desired()
	gate := gateRunner{h: h}
	h.road = o.Road(gate, gate.Check)
	return h
}

// ServeHTTP checks the path, answers an exact repeat of the upload that made the live release live, and hands the
// rest to the desired road; a call the gate runner ran is answered from its outcome, any other as the road answered
// it.
func (h *deployHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.LocationDeployRoute()
	location := r.PathValue(chain.LocationParam)
	environment, ok := route.Environment(r)
	if !locationName.MatchString(location) || !ok {
		refuse(w, route, chain.CodeLocationNotAttached)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, route.MaxBody))
	if err != nil {
		refuse(w, route, chain.CodeBodyTooLarge)
		return
	}
	upload := digestOf(raw)
	if was, done := h.memo.of(keyOf(location, environment)); done && was.Upload == upload && isFor(raw, location) {
		h.answer(w, http.StatusOK, location, environment)
		return
	}
	c := &deployCall{location: location, upload: upload}
	inner := r.Clone(context.WithValue(r.Context(), callKey{}, c))
	inner.Body = io.NopCloser(bytes.NewReader(raw))
	got := &captured{header: http.Header{}, status: http.StatusOK}
	h.road.ServeHTTP(got, inner)
	h.finish(w, c, got, environment)
}

// isFor says whether an upload's desired state names the location. It is read before the signature is checked, so it
// only decides whether a repeat may be answered from what is kept; any other upload goes to the road, which refuses it.
func isFor(raw []byte, location string) bool {
	var upload struct {
		Desired struct {
			Payload []byte `json:"payload"`
		} `json:"desired"`
	}
	var desired egret.DesiredState
	return json.Unmarshal(raw, &upload) == nil && json.Unmarshal(upload.Desired.Payload, &desired) == nil &&
		desired.Location == location
}

// finish answers a call the desired road has judged: as the road did when the gate runner did not run or still waits,
// else from the runner's outcome.
func (h *deployHandler) finish(w http.ResponseWriter, c *deployCall, got *captured, environment string) {
	switch {
	case !c.ran || c.outcome.Pending:
		got.replay(w)
	case c.outcome.Code != "":
		maps.Copy(w.Header(), got.header)
		refused := outcomeRefusal(chain.LocationDeployRoute(), c.outcome.Code)
		if c.sentence != "" {
			refused.Sentence = c.sentence
		}
		chain.WriteRefusal(w, refused)
	case c.repeat:
		h.answer(w, http.StatusOK, c.location, environment)
	default:
		h.answer(w, http.StatusCreated, c.location, environment)
	}
}

// deployCall is what the gate runner did with one call: whether it judged it, its outcome and whether it was a repeat.
type deployCall struct {
	location string
	upload   string
	ran      bool
	repeat   bool
	outcome  seams.Outcome
	sentence string
}

type callKey struct{}

// gateRunner is the seams.DesiredRunner the desired road hands a verified upload to on the deploy route.
type gateRunner struct{ h *deployHandler }

// Check refuses an upload signed for another location or for none (desired-other-location), then every deploy of a gate
// with no image key. Both come before the road takes the upload's sequence, so the same upload still works at its own
// location, and here once the key is set.
func (g gateRunner) Check(ctx context.Context, desired egret.DesiredState) string {
	c, ok := ctx.Value(callKey{}).(*deployCall)
	switch {
	case !ok:
		return chain.CodeStateNotWritable
	case desired.Location != c.location:
		c.outcome = failed(chain.CodeDesiredOtherLocation)
	case g.h.o.NoImageKey:
		c.outcome = failed(chain.CodeGateImageKeyMissing)
	default:
		return ""
	}
	c.ran = true
	if g.h.o.Releases != nil {
		g.h.o.Releases.RefusedRelease(desired.Environment, desired.ReleaseDigest, c.outcome.Code)
	}
	return c.outcome.Code
}

// Run answers the release live now in the environment with its first outcome; else it deploys, keeps the release as
// live, and lists every refusal in refused_releases. A live release that cannot be kept is answered
// state-not-writable. A role refusal keeps nothing: the next call assumes the role again.
func (g gateRunner) Run(ctx context.Context, up seams.DesiredUpload) seams.Outcome {
	h := g.h
	c, ok := ctx.Value(callKey{}).(*deployCall)
	if !ok {
		return failed(chain.CodeStateNotWritable)
	}
	h.serial.Lock()
	defer h.serial.Unlock()
	c.ran = true
	environment, release := up.Desired.Environment, up.Desired.ReleaseDigest
	key := keyOf(c.location, environment)
	if was, done := h.memo.of(key); done && was.Release == release {
		c.repeat, c.outcome = true, seams.Outcome{Stage: seams.StageLive}
		return c.outcome
	}
	c.outcome = g.deploy(ctx, c, up)
	if c.outcome.Stage == seams.StageLive && h.memo.put(key, live{Release: release, Upload: c.upload}) != nil {
		c.outcome = failed(chain.CodeStateNotWritable)
	}
	if c.outcome.Code != "" && !c.outcome.Pending && h.o.Releases != nil {
		h.o.Releases.RefusedRelease(environment, release, c.outcome.Code)
	}
	return c.outcome
}

// attachmentOf reads the attachment a deploy goes to, and gives the refusal code of one that is missing or whose
// environment two locations hold (location-environment-shared).
func (g gateRunner) attachmentOf(c *deployCall, environment string) (Attachment, string) {
	attachment, attached, err := g.h.o.Attached.Of(c.location, environment)
	switch {
	case err != nil:
		return attachment, chain.CodeStateNotWritable
	case !attached:
		return attachment, chain.CodeLocationNotAttached
	}
	sharing, err := g.h.o.Attached.Sharing(attachment)
	switch {
	case err != nil:
		return attachment, chain.CodeStateNotWritable
	case len(sharing) > 1:
		c.sentence = sharedSentence(c.location, sharing)
		return attachment, chain.CodeLocationShared
	}
	return attachment, ""
}

// deploy reads the attachment, builds the driver for this call, runs the pipeline over it and, when Deploy failed,
// deploys the environment's last live release again with the same driver. A rollback that is not kept or does not go
// live lists its release in refused_releases as location-driver-failed, so Egret is told the environment may be in
// neither release. An image signed with another key, or one release more than may wait, changed nothing, so nothing is
// rolled back.
func (g gateRunner) deploy(ctx context.Context, c *deployCall, up seams.DesiredUpload) seams.Outcome {
	h, location := g.h, c.location
	environment := up.Desired.Environment
	attachment, code := g.attachmentOf(c, environment)
	if code != "" {
		return failed(code)
	}
	driver, err := h.o.driverFor(ctx, Place{Location: location, Account: attachment.Account, Region: attachment.Region})
	if err != nil {
		return failed(driverCode(err))
	}
	h.exec.bind(ctx, driver, attachment.Ref())
	outcome := h.runner.Run(ctx, up)
	switch code := h.exec.unbind(); code {
	case "":
		return outcome
	case chain.CodeGateImageKeyWrong, chain.CodeGatePinLimit:
		return g.unchanged(c, code)
	}
	last, ok := h.memo.of(keyOf(location, environment))
	if !ok {
		return failed(chain.CodeLocationDriverFailed)
	}
	h.exec.bind(ctx, drivers.GoingBack(driver), attachment.Ref())
	back, kept := h.runner.Rerun(ctx, environment, last.Release)
	if (h.exec.unbind() != "" || !kept || back.Stage != seams.StageLive) && h.o.Releases != nil {
		h.o.Releases.RefusedRelease(environment, last.Release, chain.CodeLocationDriverFailed)
	}
	return failed(chain.CodeLocationDriverFailed)
}

// unchanged is the refusal of a deploy that changed nothing, with the counts of one over the limit of waiting releases.
func (g gateRunner) unchanged(c *deployCall, code string) seams.Outcome {
	if code == chain.CodeGatePinLimit {
		c.sentence = limitSentence(g.h.exec.limit)
	}
	return failed(code)
}

// outcomeRefusal is the refusal of a run's code: as the route lists it, and a code it does not list, such as an action
// off the gate's list, 409 as the desired road answers it; only state-not-writable is 500.
func outcomeRefusal(route chain.Route, code string) chain.Refused {
	refused := route.Refuse(code)
	if refused.Status == http.StatusInternalServerError && code != chain.CodeStateNotWritable {
		refused.Status = http.StatusConflict
	}
	return refused
}

func failed(code string) seams.Outcome { return seams.Outcome{Stage: seams.StageFailed, Code: code} }

// captured keeps what the desired road answered, so the route answers in its own shape when the gate runner ran.
type captured struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (c *captured) Header() http.Header         { return c.header }
func (c *captured) Write(b []byte) (int, error) { return c.body.Write(b) }
func (c *captured) WriteHeader(status int)      { c.status = status }

func (c *captured) replay(w http.ResponseWriter) {
	maps.Copy(w.Header(), c.header)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(c.status)
	_, _ = w.Write(c.body.Bytes())
}

// answer answers a deploy with the location answer: 201 deployed, 200 a repeat of a deploy already done.
func (h *deployHandler) answer(w http.ResponseWriter, status int, location, environment string) {
	write(w, status, answerOf(location, environment, h.o.secretsPathOf(location, environment)))
}
