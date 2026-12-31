// Package cryptowire is the one place the guard and the connector start Baori's cryptography: it checks
// GODEBUG before anything listens, loads the crypto suite, applies the customer's stricter setting from the compiled
// plans, records what each connection agreed in the state folder, opens the key store for the host, imports the
// environment's memory keys, checks the key folder against the key ids stored data names, and runs the key change
// schedule, the re-lock sweep and retirement. It also serves the crypto report and the presence-gated key export.
//
// Nothing here logs, returns or serves key material: logs and errors carry key ids, algorithm names and counts only.
package cryptowire

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/awssm"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/envimport"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/filestore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/stricter"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/version"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	awssecrets "github.com/baori-ai/baori/runtime/internal/drivers/aws/secrets"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// The settings cryptowire reads.
const (
	// KeyDirSetting names the key folder of a folder key store; empty is keys/ in the state folder.
	KeyDirSetting = "BAORI_KEY_DIR"
	// TargetSetting names where Baori runs; it picks the key store backend.
	TargetSetting = "BAORI_TARGET"
	// KeysPathSetting is the folder the AWS driver gives a new function for its key secrets, which its role reaches
	// alone. A function made before it has none and keeps its keys where they are.
	KeysPathSetting = "BAORI_KEYS_PATH"
	// EnvironmentSetting names the environment, which scopes the AWS key secrets of a function with no keys path.
	EnvironmentSetting = "BAORI_ENVIRONMENT"
	regionSetting      = "AWS_REGION"
)

// The backend names the report shows.
const (
	backendMemory = "memory"
	backendFolder = "filestore"
	backendAWS    = "awssm"
)

// The refusals start-up and the export answer with, matched with errors.Is.
var (
	ErrRefused   = errors.New("start-up refused")
	ErrStatement = errors.New("the key export statement is not valid")
)

// Check refuses, before anything listens, a GODEBUG setting that turns off the suite's key exchange (FR-22): the
// environment, //go:debug lines and the go.mod godebug block the binary was built with.
func Check(getenv func(string) string) error {
	info, _ := debug.ReadBuildInfo()
	return transit.Check(getenv, info)
}

// Config is what Start reads.
type Config struct {
	// Env reads a setting or a secret by its key, through the secrets reader. Nil reads nothing.
	Env func(string) string
	// StateDir is the folder agreements and, on a folder host, the keys are kept in. Empty keeps both in memory, as a
	// guard on --store memory does.
	StateDir string
	// Plans is the folder of compiled plans; a top plan's "crypto" object is the customer's stricter setting.
	Plans string
	// AWS is the Secrets Manager client of an AWS host; nil builds one from the environment.
	AWS *call.Client
	// Now is the clock; nil is the system clock.
	Now func() time.Time
	Log *slog.Logger
}

// Wired is the started cryptography of one process.
type Wired struct {
	// Shipped is the suite as released; Suite is it with the customer's stricter setting applied.
	Shipped *suite.Suite
	Suite   *suite.Suite
	// Strict is the customer's stricter setting, nil when none.
	Strict *stricter.Setting
	// Store is the key store; Backend and Persistent describe it for the report and doctor.
	Store      keystore.Store
	Backend    string
	Persistent bool
	// Recorder keeps what each connection agreed, in the state folder.
	Recorder *transit.FileRecorder
	// Derived gives what a function makes from a key's material, without the material leaving the store's side
	// (keystore.DerivedFrom). Nil derives only the environment keys, from the environment.
	Derived func(k keystore.Key, derive func(material []byte) []byte) []byte

	env    func(string) string
	folder *filestore.Folder
	// keys checks that the key store holds each key named, nil for keys kept in memory.
	keys     func(ctx context.Context, named []cryptojob.KeyID) error
	now      func() time.Time
	log      *slog.Logger
	schedule *rotation.Schedule
	keyed    bool
	// exports is the one folder a key export is written into, exports/ in the crypto state folder, which is crypto/
	// beside the store file, so crypto/exports/ there; empty with no state folder, where the export is refused.
	exports string
}

// Start loads the suite, applies the stricter setting, sets the shared agreement recorder, opens the key store for
// the host and imports the environment's memory keys. Each refusal is one sentence.
func Start(ctx context.Context, cfg Config) (*Wired, error) {
	w := &Wired{env: cfg.Env, now: cfg.Now, log: cfg.Log}
	if cfg.StateDir != "" {
		w.exports = filepath.Join(cfg.StateDir, "exports")
	}
	if w.env == nil {
		w.env = func(string) string { return "" }
	}
	if w.now == nil {
		w.now = time.Now
	}
	if w.log == nil {
		w.log = slog.New(slog.DiscardHandler)
	}
	if err := w.suites(cfg.Plans); err != nil {
		return nil, err
	}
	w.Recorder = transit.NewFileRecorder(cfg.StateDir)
	transit.SetShared(w.Recorder)
	if err := w.openStore(cfg); err != nil {
		return nil, err
	}
	if _, err := envimport.Import(ctx, w.Store, w.env, w.now()); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	w.schedule = &rotation.Schedule{Store: w.Store, Suite: w.Suite, Now: w.now, Log: w.log}
	return w, nil
}

// suites loads the shipped suite and applies the customer's stricter setting, refusing a weaker one in its sentence.
func (w *Wired) suites(plans string) error {
	shipped, err := suite.Load()
	if err != nil {
		return fmt.Errorf("%w: the crypto suite does not load: %w", ErrRefused, err)
	}
	raw, err := PlanCrypto(plans)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	strict, err := stricter.FromPlan(raw, shipped)
	if refusal := (*stricter.Refusal)(nil); errors.As(err, &refusal) {
		return fmt.Errorf("%w: the compiled crypto setting %s is weaker than the suite: %w", ErrRefused, refusal.Path, err)
	}
	if err != nil {
		return fmt.Errorf("%w: the compiled crypto setting is weaker than the suite: %w", ErrRefused, err)
	}
	w.Shipped, w.Strict, w.Suite = shipped, strict, stricter.Apply(shipped, strict)
	return nil
}

// PlanCrypto reads the customer's crypto setting from the compiled plans: the "crypto" object of the first plan, in
// name order, that carries one. None is nil. A plan that is not JSON is left to the plan loader to refuse.
func PlanCrypto(plans string) (json.RawMessage, error) {
	if plans == "" {
		return nil, nil
	}
	names, err := filepath.Glob(filepath.Join(plans, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("the compiled plans in %s cannot be listed: %w", plans, err)
	}
	sort.Strings(names)
	for _, name := range names {
		body, err := os.ReadFile(name) //nolint:gosec // the guard's own compiled plans folder
		if err != nil {
			continue
		}
		var top struct {
			Crypto json.RawMessage `json:"crypto"`
		}
		if json.Unmarshal(body, &top) == nil && len(top.Crypto) > 0 && string(top.Crypto) != "null" {
			return top.Crypto, nil
		}
	}
	return nil, nil
}

// openStore picks the key store backend for the host (chief ruling C11).
func (w *Wired) openStore(cfg Config) error {
	if cfg.StateDir == "" {
		w.Store, w.Backend = keystore.Open(keystore.Memory()), backendMemory
		return nil
	}
	host := hostOf(w.env(TargetSetting))
	hc := keystore.HostConfig{Dir: w.env(KeyDirSetting)}
	if hc.Dir == "" {
		hc.Dir = filepath.Join(cfg.StateDir, "keys")
	}
	if host == keystore.HostAWS {
		hc.AWS, hc.AWSPrefix = cfg.AWS, awssmPrefix(w.env(KeysPathSetting), w.env(EnvironmentSetting))
		if hc.AWS == nil {
			region := w.env(regionSetting)
			hc.AWS = &call.Client{
				Settings: aws.From(w.env, region), Host: awssecrets.Service, Service: awssecrets.Service, Credentials: w.env,
			}
		}
	} else if err := os.MkdirAll(hc.Dir, 0o700); err != nil {
		return fmt.Errorf("%w: the key folder %s cannot be made; mount it read-write on a persistent volume",
			ErrRefused, hc.Dir)
	}
	backend, err := keystore.ForHost(host, hc)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	w.Store = keystore.Open(backend)
	switch kept := backend.(type) {
	case *filestore.Folder:
		w.folder, w.Backend, w.Persistent = kept, backendFolder, kept.Persistent()
		w.keys = func(_ context.Context, named []cryptojob.KeyID) error { return kept.Check(named) }
	case *awssm.Secrets:
		w.Backend, w.Persistent, w.keys = backendAWS, true, kept.Check
	}
	return nil
}

// hostOf maps BAORI_TARGET to the key store host: AWS keeps keys in Secrets Manager, Docker and every other server
// keep them in a folder, and no target is local development.
func hostOf(target string) string {
	switch target {
	case "":
		return keystore.HostLocal
	case keystore.HostAWS, keystore.HostDocker, keystore.HostLocal:
		return target
	}
	return keystore.HostSelfHosted
}

// awssmPrefix scopes the key secrets of one environment: the folder the function was given, else the one its owner
// named the environment for by hand, else none, the folder older functions share.
func awssmPrefix(folder, environment string) string {
	switch {
	case folder != "":
		return folder + "/"
	case environment != "":
		return awssm.Prefix + environment + "/"
	}
	return ""
}

// Verify is the start-up check of FR-18: the key store must hold every key id the re-lock progress record says stored
// data was sealed under, and a key folder must be writable. Keys kept in this process's memory pass.
func (w *Wired) Verify(ctx context.Context, d wire.Driver) error {
	if w.keys == nil {
		return nil
	}
	var named []cryptojob.KeyID
	if d != nil {
		p, err := rotation.LoadProgress(ctx, d)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrRefused, err)
		}
		named = slices.DeleteFunc(slices.Clone(p.KeyIDs), func(id cryptojob.KeyID) bool { return id == rotation.LegacyKey })
	}
	if err := w.keys(ctx, named); err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return nil
}

// Floor is the version floor this server holds others to: the release floor or the customer's higher one.
func (w *Wired) Floor() suite.Version { return version.Floor(w.Shipped, w.Strict) }

// SignRequest signs a request with one lock, or two when the customer's setting asks for two request locks.
func (w *Wired) SignRequest(keys []cryptojob.PrivateKey, msg []byte) ([]cryptojob.Signature, error) {
	return stricter.SignRequest(w.Suite, w.Strict, keys, msg)
}

// Listener gives a Baori listener: TLS 1.3 only with the suite's key exchange when certificates are given (C12), the
// plain listener when none are, as a guard behind its host's TLS front on a loopback address is.
func (w *Wired) Listener(l net.Listener, certs []tls.Certificate) (net.Listener, error) {
	if len(certs) == 0 {
		return l, nil
	}
	config, err := transit.ServerForBaori(w.Suite, certs)
	if err != nil {
		return nil, err
	}
	return tls.NewListener(l, config), nil
}
