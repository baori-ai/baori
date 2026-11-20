package egret

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// serveConfig is the connector's run configuration, read from the environment and the managed secret store: where Egret
// is, the enrolment code, the pinned document key, the two fingerprints a person confirms out of band, where state
// lives, and the environment and release the connector reports.
type serveConfig struct {
	address          string
	code             string
	documentKey      crypto.PublicKey
	expectServerFP   string
	expectDocumentFP string
	statePath        string
	environment      string
	release          string
}

// Serve runs the outbound-only Egret control-plane connector on the server path. It reads its configuration from the
// environment and the managed secret store, enrols with the code and document key, trusts only when a person confirms
// the two fingerprints out of band, and syncs observed state to Egret over HTTPS on the interval Egret sets until the
// process is signalled to stop. It keeps the in-process server-path timers and arms no outside wake.
func Serve(env func(string) string) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return run(ctx, env, scheduler.SystemClock{})
}

func run(ctx context.Context, env func(string) string, clock seams.Clock) error {
	cfg, err := readConfig(env)
	if err != nil {
		return err
	}
	conn, err := buildConnector(cfg, clock)
	if err != nil {
		return err
	}
	return loop(ctx, conn, cfg, clock)
}

func buildConnector(cfg serveConfig, clock seams.Clock) (*Connector, error) {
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
	if err := store.Save(state); err != nil {
		return nil, err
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
	if cfg.expectServerFP == "" || cfg.expectDocumentFP == "" {
		return prior, nil
	}
	if !enrol.Matches(cfg.expectServerFP, cfg.expectDocumentFP) {
		return prior, ErrRefused
	}
	prior.Trust = Confirmed
	prior.ServerFingerprint = server
	prior.DocumentFingerprint = document
	return prior, nil
}

func loadOrMakeKey(prior State) (*ecdsa.PrivateKey, error) {
	if prior.ServerKey != "" {
		return ParseKey(prior.ServerKey)
	}
	return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
}

func connectorOf(cfg serveConfig, enrol *Enrolment, store Store, state State, clock seams.Clock) (*Connector, error) {
	client, err := NewClient(cfg.address, enrol.Key(), clock, http.DefaultClient, nonce)
	if err != nil {
		return nil, err
	}
	conn := NewConnector(client, store, clock, wakes.Inside{}, random)
	conn.SetReport(SyncReport{
		DesiredSeq: state.Desired.Seq, DesiredHash: state.Desired.Hash,
		SnapshotSeq: state.Snapshot.Seq, SnapshotHash: state.Snapshot.Hash,
	})
	conn.SetHeld(state.Held)
	return conn, nil
}

// loop reports observed state on every interval and sleeps the wait the connector gives. It opens no inbound channel:
// the five-minute fast window for a waiting run is opened from the sync reply's Fast flag inside Sync, which Egret sets
// when a run driven through POST /api/runs is waiting, so the loop never listens for an inbound signal.
func loop(ctx context.Context, conn *Connector, cfg serveConfig, clock seams.Clock) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		report := ObservedState{
			Environment: cfg.environment, Release: cfg.release,
			Health: conn.Health().Code, At: clock.Now().Unix(),
		}
		_, wait, err := conn.Sync(ctx, report)
		if err != nil {
			fmt.Fprintf(os.Stderr, "connector: sync did not reach Egret, waiting %s\n", wait)
		}
		_ = clock.Sleep(ctx, wait)
		select {
		case <-ctx.Done():
			return nil
		default:
		}
	}
}

func readConfig(env func(string) string) (serveConfig, error) {
	cfg := serveConfig{
		address:          env("BAORI_EGRET_ADDR"),
		code:             secretValue(env, "BAORI_ENROL_CODE"),
		expectServerFP:   secretValue(env, "BAORI_EXPECT_SERVER_FINGERPRINT"),
		expectDocumentFP: secretValue(env, "BAORI_EXPECT_DOCUMENT_FINGERPRINT"),
		statePath:        env("BAORI_CONNECTOR_STATE"),
		environment:      env("BAORI_ENVIRONMENT"),
		release:          env("BAORI_RELEASE"),
	}
	if cfg.address == "" || cfg.code == "" || cfg.statePath == "" {
		return serveConfig{}, fmt.Errorf("the connector needs BAORI_EGRET_ADDR, BAORI_ENROL_CODE and BAORI_CONNECTOR_STATE")
	}
	key, err := publicKey(secretValue(env, "BAORI_EGRET_DOCUMENT_KEY"))
	if err != nil {
		return serveConfig{}, err
	}
	cfg.documentKey = key
	return cfg, nil
}

func secretValue(env func(string) string, name string) string {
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
