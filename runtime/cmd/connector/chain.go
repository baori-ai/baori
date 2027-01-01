package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/connector/egretpins"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/builder"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/engine"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/location"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	roadseams "github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/setup"
	"github.com/baori-ai/baori/runtime/internal/egret/sources"
)

// The settings and timings of the Egret chain on this server.
const (
	publicAddr       = "BAORI_CONNECTOR_PUBLIC_ADDR"
	retentionEvery   = time.Hour
	publicReadHeader = 10 * time.Second
	publicRead       = 2 * time.Minute
	publicIdle       = time.Minute
	// gateFolder is the folder under the connector's own the deploy route keeps its state, sequences and uploads in.
	gateFolder = "location-gate"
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
	audit, err := w.auditOf(file)
	if err != nil {
		return chainParts{}, err
	}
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

// auditOf is the one audit log over the state volume's audit file, signing a record that stores a request with both
// locks of the connector's key store when its cryptography started.
func (w wiring) auditOf(file io.Writer) (*chain.AuditLog, error) {
	audit := &chain.AuditLog{W: file}
	if w.crypto == nil {
		return audit, nil
	}
	locks, err := w.crypto.LockSigner(w.context())
	if err != nil {
		return nil, err
	}
	audit.Locks = locks
	return audit, nil
}

// releaseGate is the release gate bound to this connector's environment. The application is the project of the
// policy in force, read when a release is admitted, since the first policy arrives after the wiring. Its keyless check
// reads the trusted root in force at each check; production waits for the Go live confirmation and refuses a key
// paused while its removal waits.
func (w wiring) releaseGate(p chainParts, r *roadParts, roots road.Roots, environment string) *chainGate {
	return &chainGate{parts: p, gates: map[string]*gate.Gate{}, opts: gate.Options{
		Environment: environment, Policies: p.policies, Pins: p.policies, Builder: copiesOf(p.builder, p, environment),
		Layout: p.layouts, Ledger: p.ledger, Hold: p.keeper.Hold, Keyless: road.Keyless(roots, w.clock.Now),
		Audit: p.audit, Clock: w.clock.Now, GoLive: r.confirmed, Paused: p.keeper, Now: w.clock.Now,
	}}
}

// public is what the public address serves: the chain, the runtime road, the apply pipeline, the settings, the
// pinned Egret keys the viewing link is verified under, the set-up page (nil with no set-up digest) and the hook every
// road refusal reaches, the observer's, so a refusal before the runner shows in the next observed state.
type public struct {
	chain    chainParts
	road     *roadParts
	pipe     *apply.Pipeline
	settings egret.Settings
	pinned   egret.Pinned
	setup    *setup.Page
	refused  road.OnRefuse
}

// servePublic serves the policy and source uploads and the runtime road on the public address, behind the server's
// own TLS front, each behind its body limit and its per-caller limiter, and every road reply naming the policy in
// force. With no public address set, the server takes no upload.
func (w wiring) servePublic(addr string, on public) error {
	if addr == "" {
		_, _ = fmt.Fprintf(w.log, "connector: %s is unset, so this server takes no policy or source upload\n", publicAddr)
		return nil
	}
	if err := checkWired(on); err != nil {
		return err
	}
	listener, err := w.listen(addr)
	if err != nil {
		return fmt.Errorf("the connector could not listen on %s=%s: %w", publicAddr, addr, err)
	}
	server := publicServer(chain.NamingServer(serverIDOf(on.settings.Store), w.publicMux(on)))
	go func() { _ = server.Serve(listener) }()
	return nil
}

// publicMux mounts every public route. The set-up page is mounted here alone, on the TLS public address behind its
// body limit, and only on an install that carries the set-up digest.
func (w wiring) publicMux(on public) *http.ServeMux {
	p := on.chain
	mux := http.NewServeMux()
	route := w.policyOptions(p, on.road)
	mux.Handle(chain.PolicyPattern, chain.NamingPolicy(p.policies, policyapi.Route(route, chain.NewLimiter(w.clock))))
	upload := chain.SourceRoute()
	handler := sources.NewHandler(p.policies, p.sources, on.settings.Environment, w.clock)
	mux.Handle(chain.SourcePattern, chain.NamingPolicy(p.policies,
		chain.Limit(upload, chain.NewLimiter(w.clock), chain.BodyLimit(upload, handler))))
	w.mountRoad(mux, on)
	if on.setup != nil {
		limited := chain.BodyLimit(chain.Route{MaxBody: setup.MaxBody, Codes: map[int][]string{
			http.StatusRequestEntityTooLarge: {chain.CodeBodyTooLarge},
		}}, on.setup)
		mux.Handle("GET "+setup.Path, limited)
		mux.Handle("POST "+setup.Path, limited)
	}
	return mux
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

// mountLocations mounts the location gate's create, attach, deploy and operations routes over one Options. Deploy
// runs its own pipeline (own state, sequences and uploads; the chain's policy check; a release gate per environment;
// the main pipeline's trusted root in force, so a rotated root applies to deploys too) into Driver.Deploy and lists
// refusals in the observer's releases. With AWS each call assumes the customer's role. A gate folder that cannot be
// made is not an error here: the deploy route answers state-not-writable.
func (w wiring) mountLocations(mux *http.ServeMux, on public, signers roadseams.PolicySigners) {
	o := w.locationOptions(on, signers)
	mux.Handle(chain.LocationPattern, location.NewCreateHandler(o))
	mux.Handle(chain.LocationEnvironmentPattern, location.NewAttachHandler(o))
	mux.Handle(chain.LocationDeployPattern, location.NewDeployHandler(w.deployOptions(on, signers, o)))
	o.Signers = policyapi.Signers(on.chain.policies)
	mux.Handle(chain.LocationOperationsPattern, location.NewOperationsHandler(location.OperationsOptions{
		Options: o, Egret: on.road.gateKeys, Server: serverIDOf(on.settings.Store), Dir: dirOf(on.settings.Env),
	}))
}

// gateKeysOf pins the keys Egret signs gate requests with. A key that is also one of Egret's document keys, rotated
// ones among them, or one the trust policy in force lists for a person or for CI, stops the connector.
func (w wiring) gateKeysOf(s egret.Settings, pinned egret.Pinned, parts chainParts) (location.GateKeys, error) {
	state, err := s.Store.Load()
	if err != nil {
		return location.GateKeys{}, err
	}
	current, _, err := parts.current()
	if err != nil {
		return location.GateKeys{}, err
	}
	return egretpins.GateKeys(s.Env, pinned.WithRotations(state.Rotations), current.Policy)
}

// locationOptions are what the four routes of the location gate share.
func (w wiring) locationOptions(on public, signers roadseams.PolicySigners) location.Options {
	p, r, s := on.chain, on.road, on.settings
	o := location.Options{
		Signers: signers, Driver: r.driver, DriverFor: r.roleOf, Attached: &location.AttachedFiles{Dir: dirOf(s.Env)},
		Nonces: r.places, Audit: &location.AuditLog{W: p.audit.W}, Company: r.company, Now: w.clock.Now,
		Limiter: chain.NewLimiter(w.clock),
	}
	if r.driver != nil {
		o.Names = awsNames
	}
	return o
}

// deployOptions are the deploy route's own pipeline and road over the location Options.
func (w wiring) deployOptions(on public, signers roadseams.PolicySigners, o location.Options) location.DeployOptions {
	p, r, s := on.chain, on.road, on.settings
	dir := filepath.Join(dirOf(s.Env), gateFolder)
	_ = os.MkdirAll(dir, 0o700)
	pipe := &apply.Pipeline{
		Pinned: on.pipe.Pinned, Store: egret.NewFileStore(filepath.Join(dir, "state.json")), Clock: w.clock,
		Record: on.pipe.Record, PolicyCheck: on.pipe.PolicyCheck, Dir: dir, Roots: on.pipe.CurrentRoot,
		ReleaseGate: &location.Gates{Of: func(environment string) chain.ReleaseGate {
			return w.releaseGate(p, r, on.pipe, environment)
		}},
	}
	return location.DeployOptions{
		Options: o, Pipeline: pipe, Releases: r.releases, NoImageKey: r.noImageKey,
		Road: func(runner roadseams.DesiredRunner, check roadseams.DesiredCheck) http.Handler {
			return road.NewDesiredHandler(road.DesiredOptions{
				Policies: p.policies, Signers: r.gateKeys.NowhereElse(policyapi.WithCIKeys(p.policies, signers)), Runner: runner,
				Check: check, Sequences: &road.Sequences{Dir: dir}, Progress: &road.Progress{}, Pulled: r.pulled,
				Server: serverIDOf(s.Store), Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
				Walls: &gate.Walls{Now: w.clock.Now}, Keyless: road.Keyless(on.pipe, w.clock.Now),
			})
		},
	}
}
