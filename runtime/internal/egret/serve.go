package egret

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/serverid"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// serveConfig is the connector's run configuration, read from the environment and the managed secret store: where Egret
// is, the enrolment code, the pinned document key, the two fingerprints a person confirms out of band, where state
// lives, the environment and release the connector reports, the HTTPS client Egret is reached with, and the parts the
// connector command wires in.
type serveConfig struct {
	address          string
	code             string
	documentKey      crypto.PublicKey
	expectServerFP   string
	expectDocumentFP string
	statePath        string
	environment      string
	release          string
	http             *http.Client
	parts            Parts
	proofKey         []byte
	// env is read again on every sync, so a changed origin or name shows on the next one; notes is where the server
	// says how to set its origin (stderr when nil).
	env   func(string) string
	notes io.Writer
}

// Parts are what the connector command wires into the loop, since they live in sub-packages that build on this one:
// the production enrol request, the install of the first trust policy the install command carries, the observed state
// read from the guard, the apply pipeline every reply goes through, the recorder a refused reply is counted in, the
// wait for the enrolment proof key the set-up page holds, and what runs once the enrolled state is saved. A part left
// nil does nothing.
type Parts struct {
	Enrol       func(ctx context.Context, client *http.Client, request EnrolRequest) error
	FirstPolicy func(ctx context.Context) error
	Observe     func(ctx context.Context, base ObservedState, lastSeen time.Time) ObservedState
	Apply       func(ctx context.Context, reply Reply)
	Refused     func(err error)
	ProofKey    func(ctx context.Context) ([]byte, error)
	Enrolled    func()
}

// Settings is what the connector command reads to build its parts: the environment lookup, the store the state lives
// in, Egret's address, and the environment and release the connector reports.
type Settings struct {
	Env         func(string) string
	Store       Store
	Address     string
	Environment string
	Release     string
}

// Wire builds the parts over the settings.
type Wire func(Settings) (Parts, error)

// Serve runs the outbound-only Egret control-plane connector on the server path. It reads its configuration from the
// environment and the managed secret store, sends the enrol request once, trusts only when a person confirms the two
// fingerprints out of band, and syncs observed state to Egret over HTTPS on the interval Egret sets, applying every
// reply through the wired parts, until the process is signalled to stop. It keeps the in-process server-path timers and
// arms no outside wake.
func Serve(env func(string) string, wire Wire) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return run(ctx, env, scheduler.SystemClock{}, wire)
}

func run(ctx context.Context, env func(string) string, clock seams.Clock, wire Wire) error {
	cfg, err := readConfig(env)
	if err != nil {
		return err
	}
	if wire != nil {
		settings := Settings{
			Env: env, Store: NewFileStore(cfg.statePath), Address: cfg.address,
			Environment: cfg.environment, Release: cfg.release,
		}
		if cfg.parts, err = wire(settings); err != nil {
			return err
		}
	}
	cfg.proofKey, err = proofKeyOf(ctx, cfg)
	if err != nil && stopped(ctx) {
		return nil
	}
	if err != nil {
		return err
	}
	conn, err := buildConnector(ctx, cfg, clock)
	if err != nil {
		return err
	}
	return loop(ctx, conn, cfg, clock)
}

// proofKeyOf gives the enrolment proof key: the settings key when there is one, else the key the set-up page holds once
// the wait for it ends. A stop signal during the wait ends the start cleanly in run, like any normal stop.
func proofKeyOf(ctx context.Context, cfg serveConfig) ([]byte, error) {
	if wait := cfg.parts.ProofKey; wait != nil && len(cfg.proofKey) == 0 {
		return wait(ctx)
	}
	return cfg.proofKey, nil
}

func buildConnector(ctx context.Context, cfg serveConfig, clock seams.Clock) (*Connector, error) {
	store := NewFileStore(cfg.statePath)
	prior, err := store.Load()
	if err != nil {
		return nil, err
	}
	key, err := loadOrMakeKey(prior)
	if err != nil {
		return nil, err
	}
	enrol, err := NewEnrolmentWithKey(key, cfg.code, cfg.documentKey)
	if err != nil {
		return nil, err
	}
	state, err := confirmTrust(prior, enrol, key, cfg)
	if err != nil {
		return nil, err
	}
	if err := installFirst(ctx, state, cfg); err != nil {
		return nil, err
	}
	if state, err = enrolOnce(ctx, state, enrol, cfg); err != nil {
		return nil, err
	}
	if err := store.Save(state); err != nil {
		return nil, err
	}
	if cfg.parts.Enrolled != nil && state.Enrolled {
		cfg.parts.Enrolled()
	}
	return connectorOf(cfg, enrol, store, state, clock)
}

func confirmTrust(prior State, enrol *Enrolment, key *ecdsa.PrivateKey, cfg serveConfig) (State, error) {
	encoded, err := MarshalKey(key)
	if err != nil {
		return State{}, err
	}
	server, document := enrol.Fingerprints()
	prior.ServerKey = encoded
	fmt.Fprintf(os.Stderr, "connector: server fingerprint %s\nconnector: document fingerprint %s\n", server, document)
	if prior.Trust == Confirmed {
		return prior, nil
	}
	if len(cfg.proofKey) > 0 {
		return machineTrust(prior, enrol, cfg.expectDocumentFP)
	}
	if cfg.expectServerFP == "" || cfg.expectDocumentFP == "" {
		return prior, nil
	}
	if !enrol.Matches(cfg.expectServerFP, cfg.expectDocumentFP) {
		return prior, ErrFingerprintMismatch
	}
	prior.Trust = Confirmed
	prior.ServerFingerprint = server
	prior.DocumentFingerprint = document
	return prior, nil
}

// installFirst stores the first trust policy the install command carries before the enrol request leaves, so a first
// policy the chain verifier refuses stops enrolment. A connector already enrolled installs nothing.
func installFirst(ctx context.Context, state State, cfg serveConfig) error {
	if state.Enrolled || cfg.parts.FirstPolicy == nil {
		return nil
	}
	return cfg.parts.FirstPolicy(ctx)
}

// enrolOnce sends the production enrol request the first time, with the code from the secret store, the server public
// key and, when the install command carries its secret, the enrolment proof, and records that Egret accepted it under
// a new enrolment id, so a restart never spends the single-use code again. Enrolling again starts a new enrolment id
// and deletes the old enrolment's sequence counters.
func enrolOnce(ctx context.Context, state State, enrol *Enrolment, cfg serveConfig) (State, error) {
	if state.Enrolled || cfg.parts.Enrol == nil {
		return state, nil
	}
	request, err := requestOf(enrol, cfg.proofKey)
	if err != nil {
		return state, err
	}
	request = cfg.withIdentity(request)
	if err := cfg.parts.Enrol(ctx, cfg.http, request); err != nil {
		return state, err
	}
	state = state.ReEnrolled(NewEnrolmentID())
	state.Enrolled = true
	return state, nil
}

// withIdentity adds the server's origin and name to the enrol request. A server with no usable origin still enrols,
// without them, and says how to set one.
func (c serveConfig) withIdentity(request EnrolRequest) EnrolRequest {
	if c.env == nil {
		return request
	}
	identity := serverid.Of(c.env)
	request.ServerOrigin, request.ServerName = identity.Origin, identity.Name
	if note := serverid.Missing(c.env); note != "" {
		out := c.notes
		if out == nil {
			out = os.Stderr
		}
		_, _ = fmt.Fprintln(out, note)
	}
	return request
}

func loadOrMakeKey(prior State) (*ecdsa.PrivateKey, error) {
	if prior.ServerKey != "" {
		return ParseKey(prior.ServerKey)
	}
	return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
}

func connectorOf(cfg serveConfig, enrol *Enrolment, store Store, state State, clock seams.Clock) (*Connector, error) {
	client, err := NewClient(cfg.address, enrol.Key(), clock, cfg.httpClient(), nonce)
	if err != nil {
		return nil, err
	}
	conn := NewConnector(client, store, clock, wakes.Inside{}, random)
	conn.SetReport(state.Held.Report())
	conn.SetHeld(state.Held)
	return conn, nil
}

func (c serveConfig) httpClient() *http.Client {
	if c.http == nil {
		return http.DefaultClient
	}
	return c.http
}

// loop waits a random first wait, then reports observed state on every interval, applies each reply through the wired
// parts, and sleeps the wait the connector gives. It opens no inbound channel: the five-minute fast window for a
// waiting run is opened from the sync reply's Fast flag inside Sync, which Egret sets when a run driven through POST
// /api/runs is waiting, so the loop never listens for an inbound signal.
func loop(ctx context.Context, conn *Connector, cfg serveConfig, clock seams.Clock) error {
	wait := conn.FirstWait()
	for {
		_ = clock.Sleep(ctx, wait)
		if stopped(ctx) {
			return nil
		}
		wait = syncOnce(ctx, conn, cfg, clock)
	}
}

func stopped(ctx context.Context) bool {
	return ctx.Err() != nil
}

func syncOnce(ctx context.Context, conn *Connector, cfg serveConfig, clock seams.Clock) time.Duration {
	report := ObservedState{
		Environment: cfg.environment, Release: cfg.release, Health: conn.Health().Code,
		At: clock.Now().Unix(), ContractVersion: ContractVersion,
	}
	if cfg.env != nil {
		identity := serverid.Of(cfg.env)
		report.ServerOrigin, report.ServerName = identity.Origin, identity.Name
	}
	if cfg.parts.Observe != nil {
		report = cfg.parts.Observe(ctx, report, conn.LastSeen())
	}
	reply, wait, err := conn.Sync(ctx, report)
	var refusal Refusal
	if errors.As(err, &refusal) && cfg.parts.Refused != nil {
		cfg.parts.Refused(err)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "connector: sync did not complete (%s), waiting %s\n", reasonOf(err), wait)
		if errors.As(err, &refusal) {
			fmt.Fprintf(os.Stderr, "connector: %s\n", refusal.Sentence())
		}
		return wait
	}
	if cfg.parts.Apply != nil {
		cfg.parts.Apply(ctx, reply)
		conn.refresh()
	}
	return wait
}

func reasonOf(err error) string {
	var refusal Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return "unreachable"
}

func readConfig(env func(string) string) (serveConfig, error) {
	cfg := serveConfig{
		address:          env("BAORI_EGRET_ADDR"),
		code:             Secret(env, "BAORI_ENROL_CODE"),
		expectServerFP:   Secret(env, "BAORI_EXPECT_SERVER_FINGERPRINT"),
		expectDocumentFP: Secret(env, "BAORI_EXPECT_DOCUMENT_FINGERPRINT"),
		statePath:        env("BAORI_CONNECTOR_STATE"),
		environment:      env("BAORI_ENVIRONMENT"),
		release:          env("BAORI_RELEASE"),
		proofKey:         []byte(Secret(env, "BAORI_ENROL_PROOF_KEY")),
		env:              env,
	}
	if cfg.address == "" || cfg.code == "" || cfg.statePath == "" {
		return serveConfig{}, fmt.Errorf("the connector needs BAORI_EGRET_ADDR, BAORI_ENROL_CODE and BAORI_CONNECTOR_STATE")
	}
	key, err := publicKey(Secret(env, "BAORI_EGRET_DOCUMENT_KEY"))
	if err != nil {
		return serveConfig{}, err
	}
	cfg.documentKey = key
	if cfg.http, err = egretClient(Secret(env, "BAORI_EGRET_CA")); err != nil {
		return serveConfig{}, err
	}
	return cfg, nil
}

// Secret reads a value from the managed secret store: the file the name's _FILE form points at, or the name itself.
func Secret(env func(string) string, name string) string {
	if path := env(name + "_FILE"); path != "" {
		data, err := fileAt{path}.read()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(data))
	}
	return env(name)
}

func publicKey(encoded string) (crypto.PublicKey, error) {
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("the Egret document key is not base64: %w", err)
	}
	return ParsePublicKey(der)
}

func nonce() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

func random() float64 {
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)
	var value uint64
	for _, b := range raw {
		value = value<<8 | uint64(b)
	}
	return float64(value>>11) / float64(uint64(1)<<53)
}
