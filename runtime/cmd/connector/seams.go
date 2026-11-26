package main

import (
	"context"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/builder"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
)

// strictRules is the rules value of an environment that takes strict keys only; any other is a test environment.
const strictRules = "strict"

// heldCheck is the policy check the apply pipeline runs once this server holds a trust policy. Before the first
// policy arrives the server applies as it did before the chain, with the single BAORI_IMAGE_KEY check.
type heldCheck struct {
	parts chainParts
}

func (c heldCheck) Check(ctx context.Context, desired egret.DesiredState) error {
	if !c.parts.held() {
		return nil
	}
	return policyapi.Check{Store: c.parts.policies}.Check(ctx, desired)
}

// chainGate is the release gate of this connector's environment, made for the project of the policy in force.
type chainGate struct {
	parts chainParts
	opts  gate.Options
	mu    sync.Mutex
	gates map[string]*gate.Gate
}

// Admit admits the release a desired state names once this server holds a trust policy.
func (g *chainGate) Admit(ctx context.Context, desired egret.DesiredState, release, approval []byte) error {
	if !g.parts.held() {
		return nil
	}
	admit, err := g.gateOf()
	if err != nil {
		return err
	}
	return admit.Admit(ctx, desired, release, approval)
}

func (g *chainGate) gateOf() (*gate.Gate, error) {
	current, _, err := g.parts.current()
	if err != nil {
		return nil, err
	}
	project := string(current.Policy.Project)
	g.mu.Lock()
	defer g.mu.Unlock()
	if made, ok := g.gates[project]; ok {
		return made, nil
	}
	opts := g.opts
	opts.Application = project
	made, err := gate.New(opts)
	if err != nil {
		return nil, err
	}
	g.gates[project] = made
	return made, nil
}

// chainExecutor runs a desired state through the executor bound to the release ledger once this server holds a
// trust policy, and through the executor with the single BAORI_IMAGE_KEY check before.
type chainExecutor struct {
	legacy  egret.Executor
	chained egret.Executor
	parts   chainParts
}

func (e chainExecutor) Apply(desired egret.DesiredState) []egret.Report {
	if e.parts.held() {
		return e.chained.Apply(desired)
	}
	return e.legacy.Apply(desired)
}

// testCopies is the server builder as the release gate calls it: a build for a test environment keeps only its
// latest image, so a test copy never piles up builds; strict environments keep theirs for the retention sweep.
type testCopies struct {
	chain.Builder
	keep  func(ctx context.Context, testCopy, image string) error
	parts chainParts
	env   string
}

func copiesOf(b *builder.Builder, parts chainParts, environment string) testCopies {
	return testCopies{Builder: b, keep: b.KeepLatestTestCopy, parts: parts, env: environment}
}

func (t testCopies) Build(ctx context.Context, release chain.Signed, source string) (chain.BuildResult, error) {
	result, err := t.Builder.Build(ctx, release, source)
	if err != nil || t.strict() {
		return result, err
	}
	return result, t.keep(ctx, t.env, result.Image)
}

func (t testCopies) strict() bool {
	current, found, err := t.parts.current()
	if err != nil || !found || t.env == gate.Production {
		return true
	}
	environment, ok := current.Policy.Environments[t.env]
	return !ok || environment.Rules == strictRules
}
