package main

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/engine"
	"github.com/baori-ai/baori/runtime/internal/egret/observe"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
	"github.com/baori-ai/baori/runtime/internal/peers"
)

// The defaults the connector wires with when its environment names none.
const (
	defaultKid        = "egret-1"
	defaultRootKid    = "egret-root"
	defaultGuard      = "http://127.0.0.1:4317"
	defaultHealthAddr = "127.0.0.1:4319"
	healthPath        = "/health"
)

// wiring builds the connector's parts over the settings: the apply pipeline over the pinned document key, the cosign
// image key, the allowed registries and the Docker engine; the Egret chain on the state volume (the policy history, the
// release gate, the sources, the builder and the public upload routes); the observed state read from the guard with
// the refusal recorder; the production enrol request; and the loopback health endpoint.
type wiring struct {
	clock   seams.Clock
	log     io.Writer
	listen  func(addr string) (net.Listener, error)
	environ func() []string
	ctx     context.Context
	sweeps  *sync.WaitGroup
}

func (w wiring) wire(s egret.Settings) (egret.Parts, error) {
	pinned, err := pinnedOf(s.Env)
	if err != nil {
		return egret.Parts{}, err
	}
	parts, err := w.chainOf(s.Env, dirOf(s.Env))
	if err != nil {
		return egret.Parts{}, err
	}
	pipeline, refusals, err := w.pipeline(s, pinned, parts)
	if err != nil {
		return egret.Parts{}, err
	}
	observer := w.observer(s, refusals, parts)
	if err := w.serveHealth(or(s.Env("BAORI_CONNECTOR_HEALTH_ADDR"), defaultHealthAddr), observer); err != nil {
		return egret.Parts{}, err
	}
	if err := w.servePublic(s.Env(publicAddr), parts, s.Environment); err != nil {
		return egret.Parts{}, err
	}
	w.sweep(parts)
	return egret.Parts{
		Enrol: enroller(s.Address, s.Environment), Observe: observer.Observe, Apply: pipeline.Run,
		Refused: refusals.RefusedReply, FirstPolicy: firstPolicyOf(s.Env, parts),
	}, nil
}

// firstPolicyOf installs the first trust policy the install command carries, checked by machine, before enrolment.
// An install that names neither file enrols as before the chain, with the single BAORI_IMAGE_KEY check.
func firstPolicyOf(env func(string) string, parts chainParts) func(context.Context) error {
	if env(policyapi.EnvPolicyFile) == "" && env(policyapi.EnvBundleFile) == "" {
		return nil
	}
	return policyapi.Install{Store: parts.policies, First: parts.chain.First}.FromEnv(env)
}

// pipeline is the apply pipeline with the chain's policy check, release gate and release-bound executor.
func (w wiring) pipeline(s egret.Settings, pinned egret.Pinned, parts chainParts) (
	*apply.Pipeline, *observe.Refusals, error,
) {
	legacy, err := w.executor(s)
	if err != nil {
		return nil, nil, err
	}
	releases, err := w.releaseGate(parts, s.Environment)
	if err != nil {
		return nil, nil, err
	}
	chained := legacy
	chained.Releases = parts.ledger
	refusals := observe.NewRefusals(w.clock, w.log, nil)
	return &apply.Pipeline{
		Pinned: pinned, Store: s.Store, Clock: w.clock, Record: refusals, Environment: s.Environment,
		Executor: chainExecutor{legacy: legacy, chained: chained, parts: parts}, Calls: callsSinkOf(s.Env),
		PolicyCheck: heldCheck{parts: parts}, ReleaseGate: releases,
	}, refusals, nil
}

// observer reads observed state from the guard, the refusals and the chain's providers.
func (w wiring) observer(s egret.Settings, refusals *observe.Refusals, parts chainParts) *observe.Observer {
	guard := &observe.GuardAPI{
		Base: or(s.Env("BAORI_GUARD_URL"), defaultGuard), Key: egret.Secret(s.Env, "BAORI_GUARD_API_KEY"),
	}
	policies, builds, live := observeChain(parts, w.clock.Now)
	return &observe.Observer{
		Guard: guard, Refusals: refusals, Policy: policies, Build: builds, Live: live,
		Current: func() egret.DesiredState { return apply.Current(s.Store) },
	}
}

func (w wiring) executor(s egret.Settings) (egret.Executor, error) {
	imageKey, err := imageKeyOf(egret.Secret(s.Env, "BAORI_IMAGE_KEY"))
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

// dirOf is the connector's own folder on the state volume: BAORI_CONNECTOR_DIR, else the folder of its state file.
func dirOf(env func(string) string) string {
	return or(env("BAORI_CONNECTOR_DIR"), filepath.Dir(env("BAORI_CONNECTOR_STATE")))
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

// callsFeed is the setting of the file the verified who-may-call-whom list is handed to, the one the runtime's
// BAORI_PEERS_FEED names on a volume both share. Unset serves no calls between agents.
const callsFeed = "BAORI_PEERS_FEED"

// callsSinkOf is where the connector hands the verified calls list, or none when the runtime serves no calls.
func callsSinkOf(env func(string) string) apply.CallsSink {
	path := env(callsFeed)
	if path == "" {
		return nil
	}
	return peers.NewFileStore(path)
}

// imageKeyOf reads the customer's cosign public key. With none set every verify-image is refused.
func imageKeyOf(pemText string) (*ecdsa.PublicKey, error) {
	if pemText == "" {
		return nil, nil
	}
	return imagesig.ParseKey([]byte(pemText))
}

// pinnedOf pins Egret's document key under its key id with the scheme its key entry declares, and the root key that
// alone may rotate the set when one is set. The scheme is ecdsa-p256-sha256 unless BAORI_EGRET_DOCUMENT_SCHEME names
// another; a key that does not fit its scheme stops the connector with the unsupported-key sentence.
func pinnedOf(env func(string) string) (egret.Pinned, error) {
	scheme := dsse.Scheme(or(env("BAORI_EGRET_DOCUMENT_SCHEME"), string(dsse.SchemeECDSAP256SHA256)))
	document, err := publicOf(egret.Secret(env, "BAORI_EGRET_DOCUMENT_KEY"))
	if err != nil {
		return egret.Pinned{}, err
	}
	var root *dsse.Key
	if encoded := egret.Secret(env, "BAORI_EGRET_ROOT_KEY"); encoded != "" {
		public, err := publicOf(encoded)
		if err != nil {
			return egret.Pinned{}, err
		}
		root = &dsse.Key{ID: or(env("BAORI_EGRET_ROOT_KID"), defaultRootKid), Scheme: scheme, Public: public}
	}
	kid := or(env("BAORI_EGRET_DOCUMENT_KID"), defaultKid)
	pinned, err := egret.NewPinnedKeys(root, dsse.Key{ID: kid, Scheme: scheme, Public: document})
	if err != nil {
		return egret.Pinned{}, fmt.Errorf("the pinned Egret keys are refused: %s", refusalSentence(err))
	}
	return pinned, nil
}

func refusalSentence(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Sentence()
	}
	return err.Error()
}

func publicOf(encoded string) (crypto.PublicKey, error) {
	if encoded == "" {
		return nil, errors.New("set BAORI_EGRET_DOCUMENT_KEY to Egret's document public key as base64 of its PKIX DER")
	}
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("an Egret key is not base64: %w", err)
	}
	return egret.ParsePublicKey(der)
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
