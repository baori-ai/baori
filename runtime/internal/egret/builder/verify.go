package builder

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// liveLine is the last line builder.mjs prints in verify mode: the counts of baori test --made-up --json.
type liveLine struct {
	CaseTests *egret.CaseTestCounts `json:"case_tests"`
	Attacks   *egret.AttackCounts   `json:"attacks"`
}

// Verify re-runs the made-up case copies and the attack fixtures of the build that made image, in the same sandbox
// with no network, and records the result for observed state. The real case is never on the server. The build's
// scratch is removed afterwards, whatever the result.
func (b *Builder) Verify(ctx context.Context, image string) (chain.LiveResult, error) {
	b.mu.Lock()
	record, ok := b.built[image]
	delete(b.built, image)
	b.mu.Unlock()
	if !ok {
		return chain.LiveResult{}, failed(CodeFailed)
	}
	defer func() { _ = b.docker.RemoveVolume(context.WithoutCancel(ctx), record.volume) }()
	if err := b.sandboxReady(ctx); err != nil {
		return chain.LiveResult{}, err
	}
	if _, err := b.gate.take(ctx); err != nil {
		return chain.LiveResult{}, err
	}
	defer b.gate.release()
	counts, err := b.verifyIn(ctx, record.volume)
	if err != nil {
		return chain.LiveResult{}, err
	}
	live := chain.LiveResult{
		ReleaseDigest: record.release, CaseTests: *counts.CaseTests, Attacks: *counts.Attacks, At: time.Now().Unix(),
	}
	b.mu.Lock()
	b.live = &live
	b.mu.Unlock()
	return live, nil
}

func (b *Builder) verifyIn(ctx context.Context, volume string) (liveLine, error) {
	marks, err := newCanaries()
	if err != nil {
		return liveLine{}, err
	}
	name := volume + "-verify"
	_ = b.docker.Remove(ctx, name)
	defer func() { _ = b.docker.Remove(context.WithoutCancel(ctx), name) }()
	id, err := b.docker.Create(ctx, b.sandbox(name, volume, marks, "verify"))
	if err != nil {
		return liveLine{}, err
	}
	limited, cancel := context.WithTimeout(ctx, b.cfg.Timeout)
	defer cancel()
	if err := b.docker.Start(limited, id); err != nil {
		return liveLine{}, err
	}
	if _, err := b.docker.Wait(limited, id); err != nil {
		_ = b.docker.Kill(context.WithoutCancel(ctx), id)
		return liveLine{}, failed(CodeTimeout)
	}
	logs, err := b.docker.Logs(ctx, id)
	if err != nil {
		return liveLine{}, err
	}
	return lastCounts(logs)
}

// errNoCounts is a verify run that printed no counts line.
var errNoCounts = errors.New("builder: the verify run printed no case test and attack counts")

func lastCounts(logs []byte) (liveLine, error) {
	lines := bytes.Split(bytes.TrimSpace(logs), []byte("\n"))
	var read liveLine
	if json.Unmarshal(lines[len(lines)-1], &read) != nil || read.CaseTests == nil || read.Attacks == nil {
		return liveLine{}, errNoCounts
	}
	return read, nil
}
