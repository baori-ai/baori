package builder

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The result file builder.mjs writes in verify mode, read back from the container by the connector.
const (
	resultPath = "/build/result.json"
	resultName = "result.json"
)

// liveLine is the result builder.mjs writes in verify mode: the counts of the pinned runner's baori test --made-up
// --json.
type liveLine struct {
	CaseTests *egret.CaseTestCounts `json:"case_tests"`
	Attacks   *egret.AttackCounts   `json:"attacks"`
}

// Verify re-runs the made-up case copies and the attack fixtures of the source the build of image was made from,
// and records the result for observed state. It never runs what the build wrote: the source archive is unpacked
// afresh into a new scratch, and the runner is the baori CLI pinned in the builder image, run by builder.mjs in the
// sandbox with no network and no dependency installed. The connector reads the run's exit code and the structured
// result file it wrote, and refuses the result when either is off or a canary shows. A verify waits in the build
// queue and is refused with builder-busy when it is full. The real case is never on the server.
func (b *Builder) Verify(ctx context.Context, image string) (chain.LiveResult, error) {
	b.mu.Lock()
	release := b.latest[image]
	record, ok := b.images[release]
	b.mu.Unlock()
	if !ok || record.Source == "" || !digestShape.MatchString(image) {
		return chain.LiveResult{}, failed(CodeFailed)
	}
	if err := b.sandboxReady(ctx); err != nil {
		return chain.LiveResult{}, err
	}
	if err := b.gate.queued(ctx); err != nil {
		return chain.LiveResult{}, err
	}
	defer b.gate.release()
	counts, err := b.verifyIn(ctx, image, record.Source)
	if err != nil {
		return chain.LiveResult{}, err
	}
	live := chain.LiveResult{
		ReleaseDigest: release, CaseTests: *counts.CaseTests, Attacks: *counts.Attacks, At: time.Now().Unix(),
	}
	b.mu.Lock()
	b.live = &live
	b.mu.Unlock()
	return live, nil
}

// verifyIn runs the verify sandbox over a fresh scratch holding the source archive alone, within the time limit, and
// removes the container and the scratch afterwards.
func (b *Builder) verifyIn(ctx context.Context, image, source string) (liveLine, error) {
	marks, err := newCanaries()
	if err != nil {
		return liveLine{}, err
	}
	name := "baori-verify-" + strings.TrimPrefix(image, "sha256:")[:16]
	limited, cancel := context.WithTimeout(ctx, b.cfg.Timeout)
	defer cancel()
	cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), cleanupFor)
	defer stop()
	defer func() {
		_ = b.docker.Remove(cleanup, name)
		_ = b.docker.RemoveVolume(cleanup, name)
	}()
	read, err := b.verifyRun(limited, name, marks, source)
	if errors.Is(limited.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return liveLine{}, failed(CodeTimeout)
	}
	return read, err
}

func (b *Builder) verifyRun(ctx context.Context, name string, marks canaries, source string) (liveLine, error) {
	_ = b.docker.Remove(ctx, name)
	if err := b.landed(ctx, name); err != nil {
		return liveLine{}, err
	}
	if err := b.docker.CreateVolume(ctx, name); err != nil {
		return liveLine{}, err
	}
	id, err := b.docker.Create(ctx, b.sandbox(name, name, marks, "verify"))
	if err != nil {
		return liveLine{}, err
	}
	if err := b.putSource(ctx, id, marks.secret, source); err != nil {
		return liveLine{}, err
	}
	if err := b.docker.Start(ctx, id); err != nil {
		return liveLine{}, err
	}
	exit, err := b.docker.Wait(ctx, id)
	if err != nil {
		return liveLine{}, err
	}
	return b.verifyResult(ctx, id, marks, exit)
}

// verifyResult reads a verify run's result: a canary in its output or a non-zero exit fails it, and the counts come
// from the result file alone, read strictly.
func (b *Builder) verifyResult(ctx context.Context, id string, marks canaries, exit int64) (liveLine, error) {
	logs, err := b.docker.Logs(ctx, id)
	if err != nil {
		return liveLine{}, err
	}
	if code, ok := marks.caught(logs); ok {
		return liveLine{}, failed(code)
	}
	if exit != 0 {
		return liveLine{}, failed(CodeFailed)
	}
	stream, err := b.docker.Archive(ctx, id, resultPath)
	if err != nil {
		return liveLine{}, errNoCounts
	}
	defer func() { _ = stream.Close() }()
	files, err := readTree(stream, resultName, func(name string) bool { return name == resultName })
	if err != nil {
		return liveLine{}, errNoCounts
	}
	return countsOf(files[resultName])
}

// errNoCounts is a verify run that wrote no case test and attack counts.
var errNoCounts = errors.New("builder: the verify run wrote no case test and attack counts")

// countsOf reads the result file: one JSON object with both counts and nothing else.
func countsOf(raw []byte) (liveLine, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var read liveLine
	if decoder.Decode(&read) != nil || decoder.More() || read.CaseTests == nil || read.Attacks == nil {
		return liveLine{}, errNoCounts
	}
	return read, nil
}
