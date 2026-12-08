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
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/export"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/envimport"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/filestore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/report"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/stricter"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/version"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	awssecrets "github.com/baori-ai/baori/runtime/internal/drivers/aws/secrets"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// The settings cryptowire reads.
const (
	// KeyDirSetting names the key folder of a folder key store; empty is keys/ in the state folder.
	KeyDirSetting = "BAORI_KEY_DIR"
	// TargetSetting names where Baori runs; it picks the key store backend.
	TargetSetting = "BAORI_TARGET"
	// EnvironmentSetting names the environment, which scopes the AWS key secrets.
	EnvironmentSetting = "BAORI_ENVIRONMENT"
	regionSetting      = "AWS_REGION"
)

// The key export's request shape, as the CLI's crypto:export-keys sends it.
const (
	ExportPathHeader    = "x-baori-export-path"
	ExportStatementType = dsse.PayloadTypeCryptoExport
	exportAction        = "crypto.export-keys"
	statementFreshness  = 5 * time.Minute
	maxStatement        = 64 << 10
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

	env      func(string) string
	folder   *filestore.Folder
	now      func() time.Time
	log      *slog.Logger
	schedule *rotation.Schedule
	keyed    bool
}

// Start loads the suite, applies the stricter setting, sets the shared agreement recorder, opens the key store for
// the host and imports the environment's memory keys. Each refusal is one sentence.
func Start(ctx context.Context, cfg Config) (*Wired, error) {
	w := &Wired{env: cfg.Env, now: cfg.Now, log: cfg.Log}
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
		hc.AWS, hc.AWSPrefix = cfg.AWS, awssmPrefix(w.env(EnvironmentSetting))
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
	if folder, ok := backend.(*filestore.Folder); ok {
		w.folder, w.Backend, w.Persistent = folder, backendFolder, folder.Persistent()
		return nil
	}
	w.Backend, w.Persistent = backendAWS, true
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

// awssmPrefix scopes the key secrets of one environment.
func awssmPrefix(environment string) string {
	if environment == "" {
		return ""
	}
	return "baori/keys/" + environment + "/"
}

// Verify is the start-up check of FR-18: the key folder must be writable and hold every key id the re-lock progress
// record says stored data was sealed under. A store that is not a folder passes.
func (w *Wired) Verify(ctx context.Context, d wire.Driver) error {
	if w.folder == nil {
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
	if err := w.folder.Check(named); err != nil {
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

// MemoryRing is the ring memory values seal and open under (one material per key id): a tagged value opens under
// the key store key its tag names and seals under the current memory key, with the stored bytes as they are; a
// value sealed before the tag opens under the sealing key the guard derived from each environment memory key, which
// carries its own id and is never written into a tag.
func (w *Wired) MemoryRing() cryptojob.KeyRing {
	return memoryRing{KeyRing: keystore.Ring(w.Store, keystore.PurposeMemorySeal), env: w.env}
}

type memoryRing struct {
	cryptojob.KeyRing
	env func(string) string
}

// Legacy gives the derived sealing keys of the environment memory keys: live, previous, then older in list order.
func (r memoryRing) Legacy() []cryptojob.SecretKey {
	var out []cryptojob.SecretKey
	for i, root := range environmentRoots(r.env) {
		if root == nil {
			continue
		}
		keys, err := memory.Derive(root)
		if err != nil {
			continue
		}
		k, err := sealing.NewKey(legacyID(i), keys.Seal)
		if err == nil {
			out = append(out, k)
		}
	}
	return out
}

// legacyID is the id a derived legacy key is held under in this process; a legacy value names no key, so it is never
// written anywhere.
func legacyID(i int) cryptojob.KeyID {
	switch i {
	case 0:
		return "s1:env-live.legacy"
	case 1:
		return "s1:env-previous.legacy"
	}
	return cryptojob.KeyID(fmt.Sprintf("s1:env-older-%d.legacy", i-1))
}

// environmentRoots reads the environment memory keys in import order: live, previous, then older. A key that is not
// set or not readable is nil; envimport refused a broken one at start.
func environmentRoots(env func(string) string) [][]byte {
	live, _ := memory.LiveKey(env)
	previous, _ := memory.PreviousKey(env)
	older, _ := memory.OlderKeys(env)
	if live == nil {
		return nil
	}
	return append([][]byte{live, previous}, older...)
}

// DigestKey gives the subject digest key of a memory key (rotation.DigestKeyOf): derived from the environment key for
// an s1:env-* id, and through Derived for a key the schedule made.
func (w *Wired) DigestKey(id cryptojob.KeyID) ([]byte, error) {
	roots := environmentRoots(w.env)
	for i, envID := range []cryptojob.KeyID{"s1:env-live", "s1:env-previous"} {
		if id == envID && i < len(roots) && roots[i] != nil {
			return digestKeyOf(roots[i])
		}
	}
	for n := 1; n+1 < len(roots); n++ {
		if id == envimport.OlderID(n) {
			return digestKeyOf(roots[n+1])
		}
	}
	if w.Derived != nil {
		return w.storedDigestKey(id)
	}
	return nil, notAvailable(id)
}

// storedDigestKey gives the subject digest key of a key the schedule made, derived through Derived so its material
// stays on the key store's side; a derivation that cannot run gives its own refusal.
func (w *Wired) storedDigestKey(id cryptojob.KeyID) ([]byte, error) {
	k, err := w.Store.Get(context.Background(), id)
	if err != nil {
		return nil, err
	}
	var refused error
	key := w.Derived(k, func(m []byte) []byte {
		keys, err := memory.Derive(m)
		refused = err
		return keys.Digest
	})
	if refused != nil {
		return nil, refused
	}
	if key == nil {
		return nil, notAvailable(id)
	}
	return key, nil
}

// notAvailable says a memory key's subject digest key cannot be had in this build, naming the key id only.
func notAvailable(id cryptojob.KeyID) error {
	return fmt.Errorf("the subject digest key of memory key %s is not available in this build: %w", id,
		cryptojob.ErrKeyNotFound)
}

// SealerKeyed says the memory sealer seals under MemoryRing, so the re-lock sweep may move values; until it does, the
// sweep stays off, since values it re-sealed would not open under a sealer that derives its own key.
func (w *Wired) SealerKeyed() { w.keyed = true }

// Targets reads the memories the sweep moves from the compiled plans: each memory step's memory and subject kind,
// in the one tenant.
func Targets(plans string) []rotation.Target {
	names, _ := filepath.Glob(filepath.Join(plans, "*.json"))
	sort.Strings(names)
	seen := map[rotation.Target]bool{}
	var out []rotation.Target
	for _, name := range names {
		body, err := os.ReadFile(name) //nolint:gosec // the guard's own compiled plans folder
		if err != nil {
			continue
		}
		var doc any
		if json.Unmarshal(body, &doc) != nil {
			continue
		}
		for _, t := range memoryTargets(doc) {
			if !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out
}

func memoryTargets(node any) []rotation.Target {
	var out []rotation.Target
	switch v := node.(type) {
	case map[string]any:
		kind, _ := v["kind"].(string)
		name, _ := v["memory"].(string)
		subject, _ := v["subjectKind"].(string)
		if kind == "memory" && name != "" && subject != "" {
			out = append(out, rotation.Target{Tenant: memory.DefaultTenant, Memory: name, Kind: subject})
		}
		for _, child := range v {
			out = append(out, memoryTargets(child)...)
		}
	case []any:
		for _, child := range v {
			out = append(out, memoryTargets(child)...)
		}
	}
	return out
}

// Rotate runs one round: add the keys that fell due, move sealed memory values to the newest memory key, and retire
// every older memory key no value names any more. With no memory key, or a sealer not yet on the key store, it only
// adds keys.
func (w *Wired) Rotate(ctx context.Context, d wire.Driver, targets []rotation.Target) error {
	if _, err := w.schedule.Tick(ctx); err != nil {
		return err
	}
	if !w.keyed || d == nil {
		return nil
	}
	current, err := w.Store.Current(ctx, keystore.PurposeMemorySeal, w.now())
	if errors.Is(err, cryptojob.ErrKeyNotFound) || (err == nil && len(current) == 0) {
		return nil
	}
	if err != nil {
		return err
	}
	sweep := &rotation.Sweep{Driver: d, Ring: w.MemoryRing(), Targets: targets, Now: w.now, Log: w.log}
	result, err := sweep.Run(ctx)
	if err != nil || !result.Done {
		return err
	}
	return w.retire(ctx, d, targets, current)
}

// retire marks each older, announced, unretired memory key retired once no value names it; a key still in use stays.
func (w *Wired) retire(ctx context.Context, d wire.Driver, targets []rotation.Target, current []keystore.Key) error {
	entries, err := w.Store.List(ctx, keystore.PurposeMemorySeal)
	if err != nil {
		return err
	}
	r := rotation.Retirement{Store: w.Store, Driver: d, Targets: targets, Now: w.now, Log: w.log}
	for _, e := range entries {
		if !older(e, current, w.now()) {
			continue
		}
		if err := r.Retire(ctx, e.ID); err != nil && !errors.Is(err, rotation.ErrInUse) {
			return err
		}
	}
	return nil
}

// older says a memory key is an announced, unretired key older than every current one: never a key the schedule
// added and has not announced yet, which no value names only because it is not in use yet.
func older(e keystore.Entry, current []keystore.Key, now time.Time) bool {
	if e.ValidTo != nil || e.AnnounceAt == nil || e.AnnounceAt.After(now) {
		return false
	}
	return !slices.ContainsFunc(current, func(k keystore.Key) bool {
		return k.ID == e.ID || !e.ValidFrom.Before(k.ValidFrom)
	})
}

// Run rotates every period until ctx ends, logging a failed round with its sentence, which names key ids only.
func (w *Wired) Run(ctx context.Context, d wire.Driver, targets []rotation.Target, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if err := w.Rotate(ctx, d, targets); err != nil && ctx.Err() == nil {
			w.log.Warn("the key change round did not finish; it runs again on the next round",
				slog.String("error", err.Error()))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Inputs is what the report reads from this process; d is the memory store holding the re-lock progress, nil for
// none.
func (w *Wired) Inputs(ctx context.Context, d wire.Driver) report.Inputs {
	vendor, _ := suite.Vendor()
	agreements, _ := w.Recorder.List()
	in := report.Inputs{
		Context: ctx, Suite: w.Suite, Vendor: vendor, EffectiveFloor: w.Floor(), Agreements: agreements,
		Store: w.Store, KeyStore: report.KeyStore{Backend: w.Backend, Persistent: w.Persistent}, Now: w.now(),
	}
	if w.Strict != nil {
		in.StrictFloor, in.RequestLocks = w.Strict.Floor, w.Strict.RequestLocks
	}
	if d != nil {
		if p, err := rotation.LoadProgress(ctx, d); err == nil {
			in.Relock = report.RelockState{Running: p.Running, KeyID: string(p.KeyID)}
		}
	}
	return in
}

// ReportHandler serves GET /api/crypto: the crypto report, read only.
func (w *Wired) ReportHandler(d wire.Driver) http.Handler {
	return report.Handler(func(ctx context.Context) (report.Report, error) { return report.Build(w.Inputs(ctx, d)) })
}

// Presence verifies a presence-signed statement and names who signed it.
type Presence func(statement []byte) (who string, err error)

// statement is the payload the CLI signs: the action, the path and when.
type statement struct {
	Action string    `json:"action"`
	Path   string    `json:"path"`
	At     time.Time `json:"at"`
}

// Bound checks the statement's payload names the key export, the path the request names and a time within five
// minutes, after presence verified the signature over it.
func (w *Wired) Bound(path string, verify func(statement []byte) (who string, payload []byte, err error)) Presence {
	return func(raw []byte) (string, error) {
		who, payload, err := verify(raw)
		if err != nil {
			return "", err
		}
		var s statement
		if json.Unmarshal(payload, &s) != nil || s.Action != exportAction || s.Path != path {
			return "", fmt.Errorf("%w: it does not name the key export of %s", ErrStatement, path)
		}
		if age := w.now().Sub(s.At); age > statementFreshness || age < -statementFreshness {
			return "", fmt.Errorf("%w: it was signed more than five minutes ago; run the export again", ErrStatement)
		}
		return who, nil
	}
}

// ExportHandler serves POST /api/crypto/export-keys: the body is the presence-signed statement, the header names the
// new file. It answers {who, keyIds}; a refusal is one sentence and nothing is written.
func (w *Wired) ExportHandler(verify func(statement []byte) (who string, payload []byte, err error)) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		path := r.Header.Get(ExportPathHeader)
		body, err := io.ReadAll(io.LimitReader(r.Body, maxStatement))
		if err != nil || !filepath.IsAbs(path) {
			answer(rw, http.StatusBadRequest, map[string]any{
				"error": "name the new export file as an absolute path in " + ExportPathHeader + " and send the statement",
			})
			return
		}
		var ids []cryptojob.KeyID
		var who string
		log := func(event, by string, keyIDs []cryptojob.KeyID) {
			who, ids = by, keyIDs
			w.log.Info(event, slog.String("who", by), slog.Time("at", w.now().UTC()), slog.Any("keyIds", keyIDs))
		}
		if err := export.Export(r.Context(), w.Store, body, w.Bound(path, verify), path, log); err != nil {
			answer(rw, exportStatus(err), map[string]any{"error": err.Error()})
			return
		}
		answer(rw, http.StatusOK, map[string]any{"who": who, "keyIds": idStrings(ids)})
	})
}

func exportStatus(err error) int {
	switch {
	case errors.Is(err, export.ErrExists):
		return http.StatusConflict
	case errors.Is(err, export.ErrPresence):
		return http.StatusForbidden
	}
	return http.StatusServiceUnavailable
}

func idStrings(ids []cryptojob.KeyID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, string(id))
	}
	return out
}

func answer(rw http.ResponseWriter, status int, body any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.Header().Set("Cache-Control", "no-store")
	rw.WriteHeader(status)
	_ = json.NewEncoder(rw).Encode(body)
}

// ErrNoPresenceKey refuses an export when no verified policy with a presence key is at hand.
var ErrNoPresenceKey = errors.New("no presence key is in the verified policy")

// PolicyPresence verifies a statement under the strict presence keys of the verified trust policy: a person's own
// key that needs them present to sign. It names that person (or the key's label) and gives the signed payload.
func PolicyPresence(current func() (contract.TrustPolicy, bool)) func([]byte) (string, []byte, error) {
	return func(raw []byte) (string, []byte, error) {
		policy, ok := current()
		if ok {
			policy.Keys = slices.DeleteFunc(slices.Clone(policy.Keys), func(k contract.TrustPolicyKeysItem) bool {
				return !k.Presence
			})
		}
		if !ok || len(policy.Keys) == 0 {
			return "", nil, fmt.Errorf("%w; sign the trust policy with a presence key first", ErrNoPresenceKey)
		}
		for _, k := range policy.Keys {
			one := policy
			one.Keys = []contract.TrustPolicyKeysItem{k}
			keys, err := chain.KeySetOf(one, chain.ScopeStrict)
			if err != nil {
				continue
			}
			if payload, err := dsse.NewVerifier(keys).Verify(raw, ExportStatementType); err == nil {
				return whoOf(policy, string(k.KeyID)), payload, nil
			}
		}
		return "", nil, fmt.Errorf("%w: no strict presence key of the trust policy signed it", ErrStatement)
	}
}

// whoOf names the person a policy key belongs to, else its label, else its key id.
func whoOf(policy contract.TrustPolicy, id string) string {
	for _, k := range policy.Keys {
		if string(k.KeyID) != id {
			continue
		}
		for _, name := range []string{k.Person, k.Label} {
			if name = strings.TrimSpace(name); name != "" {
				return name
			}
		}
	}
	return id
}

// digestKeyOf gives the subject digest key of a memory key's root, or the derivation's refusal.
func digestKeyOf(root []byte) ([]byte, error) {
	keys, err := memory.Derive(root)
	if err != nil {
		return nil, err
	}
	return keys.Digest, nil
}
