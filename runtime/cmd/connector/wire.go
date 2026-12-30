package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/connector/egretpins"
	"github.com/baori-ai/baori/runtime/cmd/guard/cryptowire"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/auditfeed"
	"github.com/baori-ai/baori/runtime/internal/egret/engine"
	"github.com/baori-ai/baori/runtime/internal/egret/licencefeed"
	"github.com/baori-ai/baori/runtime/internal/egret/observe"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
	"github.com/baori-ai/baori/runtime/internal/egret/serverid"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
	"github.com/baori-ai/baori/runtime/internal/egret/setup"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// The defaults the connector wires with when its environment names none.
const (
	defaultGuard      = "http://127.0.0.1:4317"
	defaultHealthAddr = "127.0.0.1:4319"
	healthPath        = "/health"
)

// wiring builds the connector's parts over the settings: the apply pipeline over the pinned document key, the cosign
// image key, the allowed registries and the Docker engine; the Egret chain on the state volume (the policy history, the
// release gate, the sources, the builder and the public upload routes); the observed state read from the guard with
// the refusal and refused release recorder and the approvals the guard asked; the production enrol request; the set-up
// page that holds the enrolment proof key; the audit feed over the migrated egret_settings; and the loopback health
// endpoint.
type wiring struct {
	clock   seams.Clock
	log     io.Writer
	listen  func(addr string) (net.Listener, error)
	environ func() []string
	ctx     context.Context
	sweeps  *sync.WaitGroup
	// crypto is the connector's started cryptography: its key store signs the audit records that store a request.
	// Nil leaves the audit log without a lock signer, so such a record is refused rather than written with one lock.
	crypto *cryptowire.Wired
}

func (w wiring) wire(s egret.Settings) (egret.Parts, error) {
	w.log = &lockedLog{w: w.log}
	dir, pinned, err := folderAndPins(s.Env)
	if err != nil {
		return egret.Parts{}, err
	}
	audit, err := auditfeed.Start(w.context(), s.Env, dir, s.Env(locationCompanySetting), w.logf)
	if err != nil {
		return egret.Parts{}, err
	}
	parts, err := w.chainOf(s.Env, dir)
	if err != nil {
		return egret.Parts{}, err
	}
	w.atStart(s.Env, parts)
	roads, err := w.roadOf(s.Env, dir, parts)
	if err != nil {
		return egret.Parts{}, err
	}
	pipeline, refusals, err := w.pinnedPipeline(s, pinned, parts, roads)
	if err != nil {
		return egret.Parts{}, err
	}
	page, err := setup.FromEnv(setup.Options{Env: s.Env, Dir: dir, Store: s.Store, Clock: w.clock, Log: w.log})
	if err != nil {
		return egret.Parts{}, err
	}
	observer := w.observer(s, refusals, parts, roads, roads.sourcesOf(s.Env, parts, pipeline))
	on := public{chain: parts, road: roads, pipe: pipeline, settings: s, pinned: pinned, setup: page}
	if err := w.serveBoth(s.Env, observer, on); err != nil {
		return egret.Parts{}, err
	}
	roads.feed.write()
	w.sweep(parts)
	w.settle(parts)
	return egret.Parts{
		Enrol: page.Enrol(enroller(s.Address, s.Environment)), Observe: observer.Observe,
		Apply: applyOf(s.Env, parts, pipeline, roads.licences), Refused: roads.refusedWith(refusals), Audit: audit,
		FirstPolicy: firstPolicyOf(s.Env, parts, roads.feed), ProofKey: page.ProofKey(), Enrolled: page.Enrolled(),
	}, nil
}

// pinnedPipeline pins the keys Egret signs gate requests with, beside its document keys, and makes the pipeline.
func (w wiring) pinnedPipeline(s egret.Settings, pinned egret.Pinned, parts chainParts, roads *roadParts) (
	*apply.Pipeline, *observe.Refusals, error,
) {
	var err error
	if roads.gateKeys, err = w.gateKeysOf(s, pinned, parts); err != nil {
		return nil, nil, err
	}
	return w.pipeline(s, pinned, parts, roads)
}

// folderAndPins reads the connector's folder, refused first when neither setting names it, and the pinned Egret keys.
func folderAndPins(env func(string) string) (string, egret.Pinned, error) {
	dir, err := folderOf(env)
	if err != nil {
		return "", egret.Pinned{}, err
	}
	pinned, err := egretpins.Pinned(env)
	return dir, pinned, err
}

// applyOf takes each delivered sync reply: the statement audience and the enrolled id are read again first, as the
// policy in force may have come since the last reply and the server key is made at the first start, then the pipeline
// applies the reply and the licences it relays go to the licence feed, which verifies each against the store agents'
// own Eliyce key. The loop calls it on one goroutine.
func applyOf(env func(string) string, parts chainParts, pipeline *apply.Pipeline, licences *licencefeed.Feed,
) func(context.Context, egret.Reply) {
	enrolled := serverIDOf(pipeline.Store)
	return func(ctx context.Context, reply egret.Reply) {
		pipeline.Audience = audienceOf(env, parts)
		pipeline.ServerID = enrolled()
		pipeline.Run(ctx, reply)
		licences.Take(reply.Licences)
	}
}

// audienceOf is who an Egret statement must be for: this server's name, the one serverid.Name gives, which the enrol
// request, observed state and the viewing link carry too; and the project of the policy in force when there is one.
// A server with no origin has no name here, and the pipeline then takes a statement addressed to its enrolled id
// alone (applyOf sets it), so it still fails closed with neither. Before the first policy the project is empty, so a
// statement for this server is accepted for any project; applyOf reads this again before each reply, so a policy that
// arrives later adds the project check.
func audienceOf(env func(string) string, parts chainParts) egret.StatementAudience {
	audience := egret.StatementAudience{Server: serverid.Name(env)}
	if current, found, err := parts.current(); err == nil && found {
		audience.Project = string(current.Policy.Project)
	}
	return audience
}

// serveBoth serves the loopback health endpoint and the public address, whose road refusals reach the observer.
func (w wiring) serveBoth(env func(string) string, observer *observe.Observer, on public) error {
	on.refused = observer.RoadRefused
	if err := w.serveHealth(or(env("BAORI_CONNECTOR_HEALTH_ADDR"), defaultHealthAddr), observer); err != nil {
		return err
	}
	return w.servePublic(env(publicAddr), on)
}

// firstPolicyOf installs the first trust policy the install command carries, checked by machine, before enrolment,
// then writes the guard's policy feed. An install that names neither file enrols as before the chain, with the single
// BAORI_IMAGE_KEY check.
func firstPolicyOf(env func(string) string, parts chainParts, feed *feedWriter) func(context.Context) error {
	if env(policyapi.EnvPolicyFile) == "" && env(policyapi.EnvBundleFile) == "" {
		return nil
	}
	install := policyapi.Install{Store: parts.policies, First: parts.chain.First}.FromEnv(env)
	return func(ctx context.Context) error {
		if err := install(ctx); err != nil {
			return err
		}
		feed.write()
		return nil
	}
}

// pipeline is the apply pipeline with the chain's policy check, release gate and release-bound executor, the failed
// try counter, the trimmed C9 counts and the folder the uploads that ran live are kept in for a rollback. The gate's
// keyless check reads the trusted root the pipeline holds at each check, so a root the road accepted is used next.
func (w wiring) pipeline(s egret.Settings, pinned egret.Pinned, parts chainParts, roads *roadParts) (
	*apply.Pipeline, *observe.Refusals, error,
) {
	legacy, err := w.executor(s)
	if err != nil {
		return nil, nil, err
	}
	chained := legacy
	chained.Releases = parts.ledger
	refusals := observe.NewRefusals(w.clock, w.log, nil)
	pipeline := &apply.Pipeline{
		Pinned: pinned, Store: s.Store, Clock: w.clock, Record: observe.NewRecording(refusals, roads.releases),
		Environment: s.Environment,
		Executor:    chainExecutor{legacy: legacy, chained: chained, parts: parts},
		PolicyCheck: heldCheckOf(parts, s.Env), Tries: roads.tries, C9: roads.c9, Dir: dirOf(s.Env),
		Stage: roads.progress.Set, Audience: audienceOf(s.Env, parts),
	}
	pipeline.ReleaseGate = w.releaseGate(parts, roads, pipeline, s.Environment)
	return pipeline, refusals, nil
}

// observer reads observed state from the guard, the refusals, the chain's providers and the runtime road's blocks,
// with the releases refused and the approvals the guard asked. The policy summary counts the reach people from the
// people documents the server holds.
func (w wiring) observer(s egret.Settings, refusals *observe.Refusals, parts chainParts, roads *roadParts,
	road roadSources,
) *observe.Observer {
	guard := &observe.GuardAPI{
		Base: or(s.Env("BAORI_GUARD_URL"), defaultGuard), Key: egret.Secret(s.Env, "BAORI_GUARD_API_KEY"),
	}
	return &observe.Observer{
		Guard: guard, Refusals: refusals, Policy: parts.policies.ObservedWith(w.clock.Now, roads.people),
		Build: parts.builder.Observe, Live: parts.ledger.Live, Road: road, Releases: roads.releases.List,
		Current: func() egret.DesiredState { return apply.Current(s.Store) }, Approvals: observe.ApprovalLister(guard),
	}
}

func (w wiring) executor(s egret.Settings) (egret.Executor, error) {
	imageKey, err := egretpins.ImageKey(egret.Secret(s.Env, imageKeySetting))
	if err != nil {
		return egret.Executor{}, err
	}
	registries := map[string]bool{}
	for _, registry := range strings.Split(s.Env("BAORI_REGISTRIES"), ",") {
		if registry = strings.TrimSpace(registry); registry != "" {
			registries[registry] = true
		}
	}
	dir := dirOf(s.Env)
	docker := engine.New(or(s.Env("BAORI_DOCKER_SOCKET"), engine.DefaultSocket), s.Env("BAORI_IMAGE_REPOSITORY"),
		s.Environment, s.Release)
	runner := egret.ContainerRunner{Project: "baori", Name: "agent", Dir: dir, Engine: docker}
	return egret.Executor{
		ImageKey: imageKey, Registries: registries, Dir: dir, Runner: runner, Clock: w.clock,
		Audit: auditLog{w: w.log},
	}, nil
}

// errNoFolder stops the connector, or a command of it, when neither setting names its folder: it never keeps its keys,
// marks and applied settings in whatever folder it was started in.
var errNoFolder = errors.New("set " + settings.ConnectorDirSetting + " to the connector's folder on its state " +
	"volume, or set " + settings.ConnectorStateSetting + " to the state file in it")

// dirOf is the connector's own folder on the state volume (settings.ConnectorDir): "" when neither setting names it.
// The guard never reads it.
func dirOf(env func(string) string) string {
	return settings.ConnectorDir(env)
}

// folderOf is dirOf, or errNoFolder when neither setting names the folder.
func folderOf(env func(string) string) (string, error) {
	if dir := dirOf(env); dir != "" {
		return dir, nil
	}
	return "", errNoFolder
}

// context is what the wiring's background work runs under: the retention sweep stops with it.
func (w wiring) context() context.Context {
	if w.ctx == nil {
		return context.Background()
	}
	return w.ctx
}

func (w wiring) serveHealth(addr string, handler http.Handler) error {
	listener, err := w.listen(addr)
	if err != nil {
		return fmt.Errorf("the connector health endpoint could not listen on %s: %w", addr, err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET "+healthPath, handler)
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = server.Serve(listener) }()
	return nil
}

// auditLog writes the local audit record of every state-changing action as one line: time, action and outcome code.
type auditLog struct {
	w io.Writer
}

func (a auditLog) Record(record egret.AuditRecord) {
	_, _ = fmt.Fprintf(a.w, "connector: audit at=%d action=%s code=%s\n", record.At.Unix(), record.Action, record.Code)
}

// health is the container healthcheck: it asks the loopback health endpoint and succeeds on a 200.
func health(ctx context.Context, addr string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+healthPath, http.NoBody)
	if err != nil {
		return err
	}
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	_ = answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("the connector health endpoint answered %d", answer.StatusCode)
	}
	return nil
}

func or(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// environOf is the connector's whole environment as os.Environ gives it, or none.
func environOf(environ func() []string) []string {
	if environ == nil {
		return nil
	}
	return environ()
}

// lockedLog serializes writes to the wiring's log: the retention sweep and the removal settler write from their own
// goroutines, and a log writer such as a buffer is not safe for that.
type lockedLog struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
