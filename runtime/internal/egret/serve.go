package egret

import (
	"context"
	"crypto"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// serveConfig is the connector's run configuration, read from the environment: where Egret is, the enrolment code, the
// pinned document key, where state lives, and the environment and release the connector reports.
type serveConfig struct {
	address     string
	code        string
	documentKey crypto.PublicKey
	statePath   string
	environment string
	release     string
}

// Serve runs the outbound-only Egret control-plane connector on the server path. It reads its configuration from the
// environment, enrols with the code and document key, confirms the two fingerprints, and syncs observed state to Egret
// over HTTPS on the interval Egret sets until the process is signalled to stop. It keeps the in-process server-path
// timers and arms no outside wake.
func Serve(env func(string) string) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return run(ctx, env, scheduler.SystemClock{})
}

// run reads the configuration, builds the connector and enters the sync loop until the context is done. It takes the
// context and the clock so a test drives it without an operating-system signal or a real wait.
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
	enrol, err := NewEnrolment(cfg.code, cfg.documentKey)
	if err != nil {
		return nil, err
	}
	server, document := enrol.Fingerprints()
	fmt.Fprintf(os.Stderr, "connector: server fingerprint %s\nconnector: document fingerprint %s\n", server, document)
	state, err := enrol.Confirm(server, document)
	if err != nil {
		return nil, err
	}
	store := NewFileStore(cfg.statePath)
	if err := store.Save(state); err != nil {
		return nil, err
	}
	client, err := NewClient(cfg.address, enrol.Key(), clock, http.DefaultClient, nonce)
	if err != nil {
		return nil, err
	}
	return NewConnector(client, store, clock, wakes.Inside{}, random), nil
}

func loop(ctx context.Context, conn *Connector, cfg serveConfig, clock seams.Clock) error {
	for {
		report := ObservedState{
			Environment: cfg.environment, Release: cfg.release,
			Health: HealthOK, At: clock.Now().Unix(),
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
		address:     env("BAORI_EGRET_ADDR"),
		code:        env("BAORI_ENROL_CODE"),
		statePath:   env("BAORI_CONNECTOR_STATE"),
		environment: env("BAORI_ENVIRONMENT"),
		release:     env("BAORI_RELEASE"),
	}
	if cfg.address == "" || cfg.code == "" || cfg.statePath == "" {
		return serveConfig{}, fmt.Errorf("the connector needs BAORI_EGRET_ADDR, BAORI_ENROL_CODE and BAORI_CONNECTOR_STATE")
	}
	key, err := publicKey(env("BAORI_EGRET_DOCUMENT_KEY"))
	if err != nil {
		return serveConfig{}, err
	}
	cfg.documentKey = key
	return cfg, nil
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
