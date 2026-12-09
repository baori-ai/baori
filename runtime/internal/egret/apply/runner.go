package apply

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/fixit"
	road "github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// production is the environment whose failed tries are never counted: a person fixes production by hand.
const production = "production"

// keptReleases is how many desired uploads that ran are kept for a rollback, more than the five a rollback may name.
const keptReleases = 10

// digestPattern is a release digest a kept file may be named by.
var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// keptFolder is the folder under Dir the desired uploads that ran are kept in, one file per release digest.
const keptFolder = "road-releases"

// lastingRefusals are the executor codes that refuse the desired state itself. Any other code, such as an engine that
// failed to start a container, is a passing failure the person may try again.
func lastingRefusals() []string {
	return []string{egret.CodeActionOffList, egret.CodeImageRefused, egret.CodeRegistryBad}
}

// Runner is the one verify, check, gate and execute path of the runtime road: seams.DesiredRunner over a pipeline.
type Runner struct {
	p *Pipeline
}

// Desired is the pipeline's desired-state runner, the seams.DesiredRunner the road's desired handler hands uploads to.
func (p *Pipeline) Desired() *Runner {
	return &Runner{p: p}
}

// Run takes one desired upload the road handler accepted (signer in the policy, this environment, a rising sequence)
// through the rest of the path, in this order: the contract version and environment, the trusted root it references,
// the policy check and the release gate with the upload's bundles, then the executor. A production release waiting
// for its Go live confirmation is Pending at stage received. Only a run that went live advances the desired mark and
// is kept for a rollback. A failed try of a non-production environment is counted; a live one resets the count.
func (r *Runner) Run(ctx context.Context, up road.DesiredUpload) road.Outcome {
	p := r.p
	p.mu.Lock()
	defer p.mu.Unlock()
	state, err := p.Store.Load()
	if err != nil {
		return failed(chain.CodeStateNotWritable)
	}
	desired := up.Desired
	if code := p.check(desired); code != "" {
		p.refusedRelease(desired, code)
		return failed(p.record(code))
	}
	if code := p.rootCheck(state, desired.TrustedRootRef); code != "" {
		if p.Record != nil {
			p.Record.Refused(ClassSignature, code)
		}
		p.refusedRelease(desired, code)
		return failed(code)
	}
	if err := p.chainCheck(ctx, desired, up.ReleaseBundle, up.ApprovalBundle); err != nil {
		return p.refusedByChain(ctx, desired, err)
	}
	outcome := p.execute(ctx, desired)
	if outcome.Stage != road.StageLive {
		return outcome
	}
	p.keep(up)
	_ = p.Store.Save(advanced(state, up))
	return outcome
}

// Rerun runs a release that ran before on this server again, as a rollback does: no rebuild, no page and no gate,
// since it was admitted when it first ran. It gives false when no upload of that release is kept.
func (r *Runner) Rerun(ctx context.Context, environment, releaseDigest string) (road.Outcome, bool) {
	p := r.p
	p.mu.Lock()
	defer p.mu.Unlock()
	up, ok := p.kept[releaseDigest]
	if !ok {
		up, ok = p.readKept(releaseDigest)
	}
	if !ok || up.Desired.Environment != environment {
		return road.Outcome{}, false
	}
	state, err := p.Store.Load()
	if err != nil {
		return failed(chain.CodeStateNotWritable), true
	}
	outcome := p.execute(ctx, up.Desired)
	if outcome.Stage == road.StageLive {
		_ = p.Store.Save(advanced(state, up))
	}
	return outcome, true
}

// check refuses a desired state on another contract version or naming another environment than the server's.
func (p *Pipeline) check(desired egret.DesiredState) string {
	if desired.ContractVersion != egret.ContractVersion {
		return egret.ErrContractVersion.Code
	}
	if p.Environment != "" && desired.Environment != p.Environment {
		return CodeEnvironment
	}
	return ""
}

// refusedByChain is the outcome of a chain refusal: a production release waiting for its Go live confirmation is
// pending, any other named refusal failed and counted under its class, and an error with no code failed as a passing
// failure. None is a failed try; a release outside the policy waits on a person.
func (p *Pipeline) refusedByChain(ctx context.Context, desired egret.DesiredState, err error) road.Outcome {
	var refusal egret.Refusal
	if !errors.As(err, &refusal) {
		return failed(CodeRetry)
	}
	if refusal.Code == chain.CodeGoLiveNoPasskey {
		return road.Outcome{Stage: road.StageReceived, Code: refusal.Code, Pending: true}
	}
	if fixit.NeedsPerson(refusal.Code) {
		p.waitOnPerson(ctx, desired.Environment)
	}
	p.refusedRelease(desired, refusal.Code)
	return failed(p.record(refusal.Code))
}

// execute runs a desired state through the executor: live when every report applied, otherwise failed with the first
// lasting refusal, counted, or CodeRetry for a passing failure. A failed try of a non-production environment is
// counted, a live one resets the count. An action off the policy's list is not a failed try: it waits on a person.
func (p *Pipeline) execute(ctx context.Context, desired egret.DesiredState) road.Outcome {
	var reports []egret.Report
	if p.Stage != nil {
		reports = p.applyInStages(desired)
	} else {
		reports = p.Executor.Apply(desired)
	}
	for _, report := range reports {
		if report.Code == egret.CodeApplied {
			continue
		}
		if fixit.NeedsPerson(report.Code) {
			p.waitOnPerson(ctx, desired.Environment)
		} else {
			p.tried(ctx, desired.Environment, false)
		}
		if !slices.Contains(lastingRefusals(), report.Code) {
			return failed(CodeRetry)
		}
		if p.Record != nil {
			p.Record.Refused(ClassAction, report.Code)
		}
		p.refusedRelease(desired, report.Code)
		return failed(report.Code)
	}
	p.tried(ctx, desired.Environment, true)
	return road.Outcome{Stage: road.StageLive}
}

// tried tells the try counter how a try of a non-production environment ended. Production is never counted.
func (p *Pipeline) tried(ctx context.Context, environment string, live bool) {
	if p.Tries == nil || environment == production {
		return
	}
	if live {
		_ = p.Tries.Live(ctx, environment)
		return
	}
	_, _ = p.Tries.Failed(ctx, environment)
}

// personWaiter is a try counter that also marks an environment waiting on a person; fixit.Counter is one.
type personWaiter interface {
	WaitOnPerson(ctx context.Context, environment string) error
}

// waitOnPerson marks a non-production environment waiting on a person: the trust policy refused its try, so trying
// again cannot fix it. Its count is left as it is; production keeps neither.
func (p *Pipeline) waitOnPerson(ctx context.Context, environment string) {
	waiter, ok := p.Tries.(personWaiter)
	if !ok || environment == production {
		return
	}
	if err := waiter.WaitOnPerson(ctx, environment); err != nil {
		slog.Warn("the wait on a person could not be recorded; check the state volume", "environment", environment,
			"error", err)
	}
}

// record counts a refusal under its class and gives its code.
func (p *Pipeline) record(code string) string {
	if p.Record != nil {
		p.Record.Refused(ClassOf(code), code)
	}
	return code
}

func failed(code string) road.Outcome {
	return road.Outcome{Stage: road.StageFailed, Code: code}
}

// advanced is the state after a desired upload went live: its mark and the held document the sync report names.
func advanced(state egret.State, up road.DesiredUpload) egret.State {
	token := string(up.Envelope)
	seq := egret.Seq(up.Desired.Sequence)
	state = state.Applied(egret.DesiredStream, seq, hashOf(token))
	state.Held.DesiredToken, state.Held.DesiredSeq = token, seq
	state.Held.DesiredHash = digestOf(PayloadOf(token))
	return state
}

// kept is one desired upload that went live, as a rollback runs it again.
type kept = road.DesiredUpload

// keptFile is a kept upload on disk: the envelope and bundles as received.
type keptFile struct {
	Envelope       []byte    `json:"envelope"`
	ReleaseBundle  []byte    `json:"release_bundle"`
	ApprovalBundle []byte    `json:"approval_bundle,omitempty"`
	ReceivedAt     time.Time `json:"received_at,omitzero"`
}

// keep holds an upload that went live by its release digest, in memory and, with a Dir, in a 0600 file, keeping the
// keptReleases newest.
func (p *Pipeline) keep(up road.DesiredUpload) {
	digest := up.Desired.ReleaseDigest
	if !digestPattern.MatchString(digest) {
		return
	}
	if p.kept == nil {
		p.kept = map[string]kept{}
	}
	p.kept[digest] = up
	if p.Dir == "" {
		p.trimMemory(digest)
		return
	}
	dir := filepath.Join(p.Dir, keptFolder)
	data, err := json.Marshal(keptFile{
		Envelope: up.Envelope, ReleaseBundle: up.ReleaseBundle, ApprovalBundle: up.ApprovalBundle,
		ReceivedAt: up.ReceivedAt,
	})
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, fileOf(digest)), data, 0o600)
	p.trimDisk(dir)
	p.trimMemory(digest)
}

// trimMemory keeps only the upload just kept in memory once a Dir holds them all, or at most keptReleases otherwise.
func (p *Pipeline) trimMemory(newest string) {
	limit := keptReleases
	if p.Dir != "" {
		limit = 1
	}
	for digest := range p.kept {
		if len(p.kept) <= limit {
			return
		}
		if digest != newest {
			delete(p.kept, digest)
		}
	}
}

// trimDisk removes the oldest kept files past keptReleases.
func (p *Pipeline) trimDisk(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= keptReleases {
		return
	}
	type aged struct {
		name string
		at   int64
	}
	var files []aged
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil {
			files = append(files, aged{name: entry.Name(), at: info.ModTime().UnixNano()})
		}
	}
	slices.SortFunc(files, func(a, b aged) int { return int(a.at - b.at) })
	for _, old := range files[:max(0, len(files)-keptReleases)] {
		_ = os.Remove(filepath.Join(dir, old.name))
	}
}

// readKept reads a kept upload back from Dir, verifying nothing again but reading the desired state it holds.
func (p *Pipeline) readKept(digest string) (kept, bool) {
	if p.Dir == "" || !digestPattern.MatchString(digest) {
		return kept{}, false
	}
	data, err := os.ReadFile(filepath.Join(p.Dir, keptFolder, fileOf(digest)))
	if err != nil {
		return kept{}, false
	}
	var file keptFile
	if json.Unmarshal(data, &file) != nil {
		return kept{}, false
	}
	up := kept{
		Envelope: file.Envelope, ReleaseBundle: file.ReleaseBundle, ApprovalBundle: file.ApprovalBundle,
		ReceivedAt: file.ReceivedAt,
	}
	if json.Unmarshal(PayloadOf(string(file.Envelope)), &up.Desired) != nil {
		return kept{}, false
	}
	return up, true
}

// fileOf is the file name of a release digest: its hex digits.
func fileOf(digest string) string {
	return strings.TrimPrefix(digest, "sha256:") + ".json"
}

// maxApproved is the most releases a rollback may choose among.
const maxApproved = 5

// Last lists the releases a rollback may go back to (seams.ApprovedReleases): at most n, and never more than five, of
// the uploads that went live on this server for the environment and that it still keeps, newest sequence first, each
// with the time it was received and whether it is the one serving now.
func (p *Pipeline) Last(_ context.Context, environment string, n int) ([]road.ApprovedRelease, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	serving := Current(p.Store).ReleaseDigest
	var out []road.ApprovedRelease
	for _, up := range p.allKept() {
		if up.Desired.Environment != environment {
			continue
		}
		out = append(out, road.ApprovedRelease{
			Digest: up.Desired.ReleaseDigest, Environment: environment, Sequence: up.Desired.Sequence,
			ApprovedAt: up.ReceivedAt, Serving: up.Desired.ReleaseDigest == serving,
		})
	}
	slices.SortFunc(out, func(a, b road.ApprovedRelease) int { return cmp.Compare(b.Sequence, a.Sequence) })
	return out[:min(len(out), n, maxApproved)], nil
}

// allKept is every kept upload: the files under Dir, or the ones in memory with no Dir.
func (p *Pipeline) allKept() []kept {
	if p.Dir == "" {
		return slices.Collect(maps.Values(p.kept))
	}
	entries, _ := os.ReadDir(filepath.Join(p.Dir, keptFolder))
	var out []kept
	for _, entry := range entries {
		if up, ok := p.readKept("sha256:" + strings.TrimSuffix(entry.Name(), ".json")); ok {
			out = append(out, up)
		}
	}
	return out
}
