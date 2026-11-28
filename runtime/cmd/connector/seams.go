package main

import (
	"context"
	"reflect"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/builder"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
)

// strictRules is the rules value of an environment that takes strict keys only; any other is a test environment.
const strictRules = "strict"

// heldCheck is the policy check the apply pipeline runs once this server holds a trust policy. Once a policy was held
// the chain stays on, so a policies folder emptied later gives policy-unknown, never the fallback. Before the first
// policy arrives, a server whose BAORI_TRUST_POLICY_DIGEST names the policy it waits for refuses every desired state
// with policy-unknown, so nothing is applied without the policy; a server that names no trust policy applies as it
// did before the chain, with the single BAORI_IMAGE_KEY check.
type heldCheck struct {
	parts    chainParts
	declared bool
}

// heldCheckOf is the policy check for this server's settings: it waits for a policy when BAORI_TRUST_POLICY_DIGEST
// is set.
func heldCheckOf(parts chainParts, env func(string) string) heldCheck {
	return heldCheck{parts: parts, declared: env(trustDigestSetting) != ""}
}

func (c heldCheck) Check(ctx context.Context, desired egret.DesiredState) error {
	if !c.parts.held() {
		return c.waiting()
	}
	return policyapi.Check{Store: c.parts.policies}.Check(ctx, desired)
}

// waiting is the answer before the first policy: policy-unknown when one is declared, so the same desired state is
// tried again once the policy is sent, and nil when none is.
func (c heldCheck) waiting() error {
	if c.declared {
		return chain.Refuse(chain.CodePolicyUnknown)
	}
	return nil
}

// chainGate is the release gate of this connector's environment, made for the project of the policy in force.
type chainGate struct {
	parts chainParts
	opts  gate.Options
	mu    sync.Mutex
	gates map[string]*gate.Gate
}

// Admit admits the release a desired state names once this server holds a trust policy. Before, it lets the desired
// state through and remembers it, so the executor knows the gate did not check it against a policy.
func (g *chainGate) Admit(ctx context.Context, desired egret.DesiredState, release, approval []byte) error {
	if !g.parts.held() {
		g.parts.legacy.mark(&desired)
		return nil
	}
	g.parts.legacy.mark(nil)
	admit, err := g.gateOf()
	if err != nil {
		return err
	}
	return admit.Admit(ctx, desired, release, approval)
}

func (g *chainGate) gateOf() (*gate.Gate, error) {
	current, found, err := g.parts.current()
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, chain.Refuse(gate.CodePolicyUnknown)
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
// trust policy, and through the executor with the single BAORI_IMAGE_KEY check before. A desired state the gate let
// through before the first policy arrived, which now arrived, runs neither: it is tried again on the next sync, when
// the gate checks it against the policy.
type chainExecutor struct {
	legacy  egret.Executor
	chained egret.Executor
	parts   chainParts
}

func (e chainExecutor) Apply(desired egret.DesiredState) []egret.Report {
	unchecked := e.parts.legacy.took(desired)
	if !e.parts.held() {
		return e.legacy.Apply(desired)
	}
	if unchecked {
		return []egret.Report{{Code: apply.CodeRetry}}
	}
	return e.chained.Apply(desired)
}

// legacyRuns is the desired state the release gate let through last before this server held a trust policy.
type legacyRuns struct {
	mu   sync.Mutex
	last *egret.DesiredState
}

// mark remembers the desired state the gate let through unchecked, or forgets it on nil.
func (l *legacyRuns) mark(desired *egret.DesiredState) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.last = desired
}

// took reports whether the gate let this desired state through unchecked, and forgets it.
func (l *legacyRuns) took(desired egret.DesiredState) bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	unchecked := l.last != nil && reflect.DeepEqual(*l.last, desired)
	l.last = nil
	return unchecked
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
