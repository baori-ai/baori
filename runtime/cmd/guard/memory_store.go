package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/cmd/guard/memoryerase"

	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/runfolder"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	modelcalls "github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/secrets"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// engineParts are the parts of the engine read from the guard's options and environment: the live models, the month
// spend record they keep and the memory store.
type engineParts struct {
	// testEnv is the test environment the guard enforces on what leaves it; nil on production (ruling 9).
	testEnv   *framewire.TestEnv
	live      *engine.Models
	spend     store.Spend
	memory    *memorystep.Store
	knowledge *knowledgestep.Store
	controls  *controls.Service
}

func enginePartsOf(s serving, table *connections.Table) (engineParts, error) {
	models, spend, err := liveParts(s, table)
	if err != nil {
		return engineParts{}, err
	}
	remembered, err := memoryOf(s)
	known := knowledgeOf(s)
	if known != nil && remembered != nil {
		known.Key = remembered.Key
	}
	if known != nil && s.options.mode == engine.ModeLive {
		known.Meaning, known.Shaping = meaningOf(models), shapingOf(models)
	}
	held, made := controls.New(storeOf(s), s.clock)
	return engineParts{live: models, spend: spend, memory: remembered, knowledge: known, controls: held},
		errors.Join(err, made)
}

// meaningOf gives live searches the pinned embedding models and the model connections that embed, so only the guard
// ever calls an embedding provider. With no embedding model pinned, every search is by words.
func meaningOf(live *engine.Models) *knowledgestep.Meaning {
	if live == nil || live.Table == nil || len(live.Table.Embeddings) == 0 {
		return nil
	}
	embedders := map[string]modelcalls.Embedder{}
	for name, caller := range live.Callers {
		if embedder, ok := caller.(modelcalls.Embedder); ok {
			embedders[name] = embedder
		}
	}
	return &knowledgestep.Meaning{Models: live.Table.Embeddings, Embedders: embedders}
}

// shapingOf gives live searches with model shaping on the model lists and the guard's callers, so only the guard
// ever calls the model that shapes a result.
func shapingOf(live *engine.Models) *knowledgestep.Shaping {
	if live == nil || live.Table == nil {
		return nil
	}
	return &knowledgestep.Shaping{Table: live.Table, Callers: live.Callers}
}

// knowledgeOf is the knowledge store search lines run on. Fakes mode keeps documents for the dev session in the fake
// driver and reads folder sources in from the project the guard runs in, with no key and no model. Live mode searches
// the knowledge tables of the guard's durable store, filled by baori knowledge:sync; with no durable store a search
// there fails with a sentence.
func knowledgeOf(s serving) *knowledgestep.Store {
	if s.options.mode != engine.ModeLive {
		return &knowledgestep.Store{Driver: knowledgefake.New(), Name: knowledgefake.Name, Folders: os.DirFS(".")}
	}
	if s.kept == nil || s.kept.knowledge == nil {
		return nil
	}
	return &knowledgestep.Store{Driver: s.kept.knowledge, Name: s.kept.kind}
}

// memoryOf is the memory store memory lines run on. Fakes mode keeps memory for the dev session in the fake driver,
// sealed under a key made for the session that the guard never passes to the worker. Live mode reads its key from
// BAORI_MEMORY_KEY and keeps its records in the guard's durable store, so a remembered customer survives a restart;
// with no durable store a memory line there fails with a sentence. A plan whose memory keeps personal fields is
// refused at load while the key is unset.
func memoryOf(s serving) (*memorystep.Store, error) {
	if s.options.mode == engine.ModeLive {
		store := liveMemory(s)
		if !liveKeyed(s) {
			return store, nil
		}
		root, err := memoryKeyOf(s)
		if err != nil {
			return nil, fmt.Errorf("guard serve: %w", err)
		}
		return rotatingUnder(s, store, root)
	}
	root, err := memoryrules.SessionKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	return sealedUnder(&memorystep.Store{Driver: fake.New(), Name: fake.Name}, root)
}

// liveMemory is the live memory store over the durable store's memory records, or none until a durable store is kept.
func liveMemory(s serving) *memorystep.Store {
	if s.kept == nil || s.kept.records == nil {
		return &memorystep.Store{NoDriver: memorystep.LiveStoreLater}
	}
	return &memorystep.Store{Driver: s.kept.records, Name: s.kept.kind, Durable: true}
}

// sealedUnder gives a store the two keys derived from its memory key: one seals personal fields, one digests subjects.
func sealedUnder(store *memorystep.Store, root []byte) (*memorystep.Store, error) {
	keys, err := memoryrules.Derive(root)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	sealer, err := memoryrules.NewSealer(keys.Seal, rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	store.Key, store.Sealer = keys.Digest, sealer
	return store, nil
}

// rotatingUnder gives a live store its keys: personal fields sealed and opened through the key store's memory keys,
// each tag naming exactly the bytes stored under its id, and values sealed before the tag opened under the key derived
// from each environment memory key; subjects digested under the key read at start.
func rotatingUnder(s serving, store *memorystep.Store, root []byte) (*memorystep.Store, error) {
	crypto, err := startCrypto(context.Background(), &s)
	if err != nil {
		return nil, err
	}
	crypto.Derived = keystore.DerivedFrom
	crypto.SealerKeyed()
	keys, err := memoryrules.Derive(root)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	store.Key, store.Sealer = keys.Digest, memoryrules.NewKeyed(crypto.MemoryRing(), rand.Reader)
	return store, nil
}

// The key ids a run input is sealed under: its key is derived from the memory key for run inputs, so it never shares
// the memory key's id (one material per key id).
const (
	inputLiveKeyID     cryptojob.KeyID = "s1:input-live"
	inputPreviousKeyID cryptojob.KeyID = "s1:input-previous"
)

// memoryKeyOf reads the memory key through the secrets reader, its error naming where the reader looked.
func memoryKeyOf(s serving) ([]byte, error) {
	withSecrets(&s)
	if _, err := s.secrets.Get(memoryrules.KeyEnv); err != nil {
		return nil, fmt.Errorf("%w: %w", memoryrules.ErrKey, err)
	}
	return memoryrules.LiveKey(s.secrets.Env)
}

// liveRotation reads the memory key and the previous one through the secrets reader on each use, and gives the key
// one label derives from each.
func liveRotation(s serving, label func(memoryrules.Keys) []byte) memoryrules.Rotation {
	return func() ([]byte, []byte, error) {
		root, err := memoryKeyOf(s)
		if err != nil {
			return nil, nil, err
		}
		withSecrets(&s)
		previous, err := memoryrules.PreviousKey(s.secrets.Env)
		return keyPair(label, root, previous, err)
	}
}

// keyPair gives the key label derives from the live root and, when there is one, from the previous root, with the
// error reading the previous root gave; a derivation that cannot run gives its refusal and no key.
func keyPair(label func(memoryrules.Keys) []byte, live, previous []byte, read error) ([]byte, []byte, error) {
	roots := [][]byte{live}
	if previous != nil && read == nil {
		roots = append(roots, previous)
	}
	keys, err := labelled(label, roots)
	if err != nil {
		return nil, nil, err
	}
	if len(keys) == 1 {
		return keys[0], nil, read
	}
	return keys[0], keys[1], read
}

// labelled gives the key label derives from each memory key root, in order, or the derivation's refusal.
func labelled(label func(memoryrules.Keys) []byte, roots [][]byte) ([][]byte, error) {
	out := make([][]byte, 0, len(roots))
	for _, root := range roots {
		keys, err := memoryrules.Derive(root)
		if err != nil {
			return nil, err
		}
		out = append(out, label(keys))
	}
	return out, nil
}

// inputRotation is the rotation of a key derived from the run input root: the memory key live, or the key file.
func inputRotation(s serving, label func(memoryrules.Keys) []byte) (memoryrules.Rotation, error) {
	if liveKeyed(s) {
		return liveRotation(s, label), nil
	}
	root, err := inputRoot(s)
	if err != nil {
		return nil, err
	}
	return func() ([]byte, []byte, error) { return keyPair(label, root, nil, nil) }, nil
}

// withSecrets puts the secrets reader in front of the guard's environment, once: the --secrets folder, or the one
// BAORI_SECRETS_DIR names, before the environment, each value cached for 5 minutes on the guard's clock.
func withSecrets(s *serving) {
	if s.secrets != nil {
		return
	}
	environment := s.env
	if environment == nil {
		environment = osEnv
	}
	now := time.Now
	if s.clock != nil {
		now = s.clock.Now
	}
	sources := []secrets.Source{}
	if onAWS := storewire.AWSBackends(environment, now).Secrets; onAWS != nil {
		sources = append(sources, onAWS)
	}
	if dir := cmp.Or(s.options.secrets, environment(secrets.DirEnv)); dir != "" {
		sources = append(sources, secrets.Dir(dir))
	}
	audit := s.logger
	if audit == nil {
		audit = slog.New(slog.DiscardHandler)
	}
	s.secrets = secrets.New(now, audit, append(sources, secrets.Env(environment))...)
	s.env = s.secrets.Env
}

// secretsEnv reads secrets for a command that serves nothing, as guard mcp: BAORI_SECRETS_DIR first, then the
// environment.
func secretsEnv() func(string) string {
	s := serving{}
	withSecrets(&s)
	return s.env
}

// subjectsOf is the show and erase service over every place this guard keeps a subject. A live guard's erase refuses
// before it removes anything while BAORI_ERASE_SALT is unset, and also reaches the memory records digested under
// BAORI_MEMORY_KEY_PREVIOUS and each key in BAORI_MEMORY_KEYS_OLDER (decisions:1968). A fakes or dev guard holds no
// real person's data and erases unsalted.
func subjectsOf(
	s serving, runs store.Store, p engineParts, folders runfolder.Indexer, book checkpoints.Book,
) *subjects.Service {
	registerOtherKeyRecords(s, p.memory)
	service := &subjects.Service{
		Store: runs, Memory: saltGatedMemory(s, p.memory), Knowledge: p.knowledge, Folders: folders, Loops: book,
		Audit: s.logger,
	}
	if s.clock != nil {
		service.Now = s.clock.Now
	}
	return service
}

// inputKeyFile is the file beside the store file that holds the key a run input is sealed under while
// BAORI_MEMORY_KEY is unset. It sits in the store's folder, which .gitignore lists, so it is never committed.
const inputKeyFile = "input.key"

// sealable is a durable store that seals the run inputs it keeps.
type sealable interface {
	SealInputs(sealer sqlstore.InputSealer)
}

// sealInputs seals every run input the durable store keeps from now on, under a key derived from BAORI_MEMORY_KEY
// when it is set in live mode and from the key file beside the store otherwise, so a restarted guard opens what it
// sealed. Fakes mode never loads the key, as memory does not.
func sealInputs(s serving, st sealable) (*memoryrules.Sealer, error) {
	rotation, err := inputRotation(s, func(k memoryrules.Keys) []byte { return k.Input })
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	sealer, err := memoryrules.NewRotatingAs(inputLiveKeyID, inputPreviousKeyID, rotation, rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	st.SealInputs(sealer)
	return sealer, nil
}

func inputRoot(s serving) ([]byte, error) {
	if liveKeyed(s) {
		return memoryKeyOf(s)
	}
	return fileKey(filepath.Join(filepath.Dir(filepath.Clean(s.options.store)), inputKeyFile))
}

// fileKey reads the key file, or makes it with fresh random bytes readable by its owner only when there is none.
func fileKey(path string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return madeKey(path)
	}
	if err != nil {
		return nil, fmt.Errorf("the run input key in %s cannot be read: %w", path, err)
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("the run input key in %s is not 32 bytes as 64 hex digits; restore it, since the "+
			"stored run inputs open only under it", path)
	}
	return key, nil
}

func madeKey(path string) ([]byte, error) {
	key, err := memoryrules.SessionKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("the run input key cannot be kept in %s: %w", path, err)
	}
	if err := os.WriteFile(path, []byte(hex.EncodeToString(key)+"\n"), 0o600); err != nil {
		return nil, fmt.Errorf("the run input key cannot be kept in %s: %w", path, err)
	}
	return key, nil
}

// liveKeyed says whether this guard seals under BAORI_MEMORY_KEY: in live mode, when it is set.
func liveKeyed(s serving) bool {
	if s.options.mode != engine.ModeLive {
		return false
	}
	withSecrets(&s)
	return s.secrets.Env(memoryrules.KeyEnv) != ""
}

// saltGatedMemory is the memory store the subject service erases through: on a live guard, the engine's store with its
// driver gated on the erase salt, read through the secrets reader on each erase; on any other guard, the store as is.
func saltGatedMemory(s serving, memory *memorystep.Store) *memorystep.Store {
	if s.options.mode != engine.ModeLive || memory == nil || memory.Driver == nil {
		return memory
	}
	salt := func() string {
		withSecrets(&s)
		return s.secrets.Env(memoryerase.SaltEnv)
	}
	return &memorystep.Store{
		Driver: memoryerase.SaltGated{Driver: memory.Driver, Salt: salt}, Name: memory.Name, Key: memory.Key,
		Sealer: memory.Sealer, Real: memory.Real, Durable: memory.Durable, NoDriver: memory.NoDriver,
	}
}

// registerOtherKeyRecords registers the records under the previous key with every subject erase on a live guard keyed
// by BAORI_MEMORY_KEY, and takes them out on any other guard.
func registerOtherKeyRecords(s serving, memory *memorystep.Store) {
	if !liveKeyed(s) || memory == nil || memory.Driver == nil {
		subjects.Unregister(memoryerase.PreviousKeyPart)
		return
	}
	subjects.Register(memoryerase.PreviousKeyRecords{
		Driver: memory.Driver, Start: memory.Key,
		Keys: liveRotation(s, func(k memoryrules.Keys) []byte { return k.Digest }), Older: olderDigests(s),
		Rotated: rotatedSubjects(s),
	})
}

// rotatedSubjects gives a subject as digested under every memory key the key store keeps, the keys its rotation made
// too, or none on a guard whose cryptography has not started.
func rotatedSubjects(s serving) func(ctx context.Context, tenant, kind, id string) ([]memorywire.Subject, error) {
	crypto := s.crypto
	if crypto == nil {
		return nil
	}
	now := s.clockNow()
	return func(ctx context.Context, tenant, kind, id string) ([]memorywire.Subject, error) {
		return rotation.Subjects(ctx, crypto.Store, crypto.DigestKey, now(), tenant, kind, id)
	}
}

// olderDigests reads BAORI_MEMORY_KEYS_OLDER through the secrets reader on each use and gives the digest key of each.
func olderDigests(s serving) func() ([][]byte, error) {
	return func() ([][]byte, error) {
		withSecrets(&s)
		roots, err := memoryrules.OlderKeys(s.secrets.Env)
		if err != nil {
			return nil, err
		}
		return labelled(func(k memoryrules.Keys) []byte { return k.Digest }, roots)
	}
}
