package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/builder"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/engine"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
	"github.com/baori-ai/baori/runtime/internal/egret/sources"
)

// The settings and timings of the Egret chain on this server.
const (
	publicAddr       = "BAORI_CONNECTOR_PUBLIC_ADDR"
	retentionEvery   = time.Hour
	publicReadHeader = 10 * time.Second
	publicRead       = 2 * time.Minute
	publicIdle       = time.Minute
)

// chainParts are the Egret chain's parts on this server's state volume: the C10 verifier with the policy history,
// its keeper and the one audit log, the source store, the server builder, the image layout reader, the release
// gate's ledger and the desired state the gate let through before the first policy.
type chainParts struct {
	chain    *policy.Chain
	policies *policy.Store
	keeper   *policy.Keeper
	audit    *chain.AuditLog
	sources  *sources.Store
	builder  *builder.Builder
	layouts  builder.Layouts
	ledger   *gate.Ledger
	legacy   *legacyRuns
}

// chainOf opens every store under the connector's folder. A folder that is not writable stops the connector with
// state-not-writable and a sentence naming it.
func (w wiring) chainOf(env func(string) string, dir string) (chainParts, error) {
	verifier, err := policy.New()
	if err != nil {
		return chainParts{}, err
	}
	policies, err := policy.OpenStore(dir)
	if err != nil {
		return chainParts{}, err
	}
	file, err := policies.OpenAudit()
	if err != nil {
		return chainParts{}, err
	}
	audit := &chain.AuditLog{W: file}
	held, err := sources.NewStore(dir)
	if err != nil {
		return chainParts{}, err
	}
	ledger, err := gate.OpenLedger(dir)
	if err != nil {
		return chainParts{}, err
	}
	cfg, err := builder.FromEnv(environOf(w.environ))
	if err != nil {
		return chainParts{}, err
	}
	cfg.StateDir = dir
	docker := engine.Dial(or(env("BAORI_DOCKER_SOCKET"), engine.DefaultSocket))
	built, err := builder.Open(builder.Options{Config: cfg, Docker: docker, Sources: held})
	if err != nil {
		return chainParts{}, err
	}
	return chainParts{
		chain: verifier, policies: policies, audit: audit, sources: held, ledger: ledger, legacy: &legacyRuns{},
		keeper:  &policy.Keeper{Chain: verifier, Store: policies, Audit: audit, Clock: w.clock.Now},
		builder: built,
		layouts: builder.Layouts{Docker: docker},
	}, nil
}

// releaseGate is the release gate bound to this connector's environment. The application is the project of the
// policy in force, read when a release is admitted, since the first policy arrives after the wiring.
func (w wiring) releaseGate(p chainParts, environment string) (*chainGate, error) {
	root, err := keyless.Shipped()
	if err != nil {
		return nil, fmt.Errorf("reading the trusted root this build ships: %w", err)
	}
	return &chainGate{parts: p, gates: map[string]*gate.Gate{}, opts: gate.Options{
		Environment: environment, Policies: p.policies, Pins: p.policies, Builder: copiesOf(p.builder, p, environment),
		Layout: p.layouts, Ledger: p.ledger, Hold: p.keeper.Hold, Keyless: gate.KeylessUnder(root, w.clock.Now),
		Audit: p.audit, Clock: w.clock.Now,
	}}, nil
}

// servePublic serves PUT /_baori/v1/policies/{digest} and PUT /_baori/v1/sources/{source_digest} on the public
// address, behind the server's own TLS front, each behind its body limit, its per-caller limiter and its per-signer
// limiter. With no public address set, the server takes no upload.
func (w wiring) servePublic(addr string, p chainParts, environment string) error {
	if addr == "" {
		_, _ = fmt.Fprintf(w.log, "connector: %s is unset, so this server takes no policy or source upload\n", publicAddr)
		return nil
	}
	listener, err := w.listen(addr)
	if err != nil {
		return fmt.Errorf("the connector could not listen on %s=%s: %w", publicAddr, addr, err)
	}
	mux := http.NewServeMux()
	route := policyapi.Options{
		Store: p.policies, Accept: p.accept, Clock: w.clock, Audit: p.audit, Signers: chain.NewLimiter(w.clock),
	}
	mux.Handle(chain.PolicyPattern, policyapi.Route(route, chain.NewLimiter(w.clock)))
	upload := chain.SourceRoute()
	handler := sources.NewHandler(p.policies, p.sources, environment, w.clock)
	mux.Handle(chain.SourcePattern, chain.Limit(upload, chain.NewLimiter(w.clock), chain.BodyLimit(upload, handler)))
	server := publicServer(mux)
	go func() { _ = server.Serve(listener) }()
	return nil
}

// publicServer is the public upload server: the header cap carries the largest source bundle, and a caller that
// sends its headers, its request or nothing at all too slowly is cut off. The source route sets its own read
// deadline before each body read, from its idle time and the declared size, so a large upload outlives ReadTimeout.
func publicServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler: handler, MaxHeaderBytes: sources.MaxHeaderBytes, ReadHeaderTimeout: publicReadHeader,
		ReadTimeout: publicRead, IdleTimeout: publicIdle,
	}
}

// sweep runs the release retention every hour: sources and builds no kept release needs are removed. It runs until
// the wiring's context ends, counted in sweeps when the caller waits for it to stop.
func (w wiring) sweep(p chainParts) {
	retention := sources.Retention{
		Sources: p.sources, Builds: p.builder, Catalog: p.ledger, Clock: w.clock,
		RollbackKeep: sources.DefaultRollbackKeep,
	}
	every := func() {
		retention.Every(w.context(), retentionEvery, func(err error) {
			_, _ = fmt.Fprintln(w.log, "connector: retention:", err)
		})
	}
	if w.sweeps == nil {
		go every()
		return
	}
	w.sweeps.Go(every)
}

// current is the policy in force with its parsed document; found is false before the first policy.
func (p chainParts) current() (policy.Current, bool, error) {
	history, err := p.policies.History()
	if err != nil {
		return policy.Current{}, false, err
	}
	return p.chain.CurrentOf(history)
}

// held reports whether this server holds a trust policy, or ever held one. Once it does, every desired state goes
// through the chain: the first policy found latches the ledger, so a policies folder emptied or restored later keeps
// the chain on and never falls back to the single BAORI_IMAGE_KEY check. A store that cannot be read counts as held,
// so the chain fails closed.
func (p chainParts) held() bool {
	_, found, err := p.policies.Current()
	if err != nil {
		return true
	}
	if found {
		_ = p.ledger.Latch()
		return true
	}
	return p.ledger.Latched()
}

// accept is the policy route's chain verifier: the next policy against the policy in force.
func (p chainParts) accept(_, next chain.Signed, now time.Time) error {
	current, _, err := p.current()
	if err != nil {
		return err
	}
	_, err = p.chain.Accept(current, next.Bundle, now)
	if errors.Is(err, policy.ErrNotPolicy) {
		return chain.Refuse(policyapi.CodeBadBundle)
	}
	return err
}

func warningOf(devices []string) string {
	warning := fmt.Sprintf("%d devices of the previous policy are no longer trusted.", len(devices))
	for _, device := range devices {
		warning += fmt.Sprintf("\nThe device %q signs nothing until the new policy adds it again.", device)
	}
	return warning
}

// observeChain binds the observed-state parts: the policy in force with its alarms at the connector's clock, the
// builder and the checks re-run live.
func observeChain(p chainParts, clock func() time.Time) (
	func(context.Context) *egret.PolicySummary,
	func(context.Context) (*egret.BuildState, *egret.BuilderCounts),
	func(context.Context) *egret.LiveResult,
) {
	return p.policies.Observed(clock), p.builder.Observe, p.ledger.Live
}
