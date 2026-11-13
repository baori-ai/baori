package main

import (
	"crypto/rand"
	"fmt"
	"os"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/store"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	modelcalls "github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// engineParts are the parts of the engine read from the guard's options and environment: the live models, the month
// spend record they keep and the memory store.
type engineParts struct {
	live      *engine.Models
	spend     store.Spend
	memory    *memorystep.Store
	knowledge *knowledgestep.Store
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
	return engineParts{live: models, spend: spend, memory: remembered, knowledge: known}, err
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
		if s.env(memoryrules.KeyEnv) == "" {
			return store, nil
		}
		root, err := memoryrules.LiveKey(s.env)
		if err != nil {
			return nil, fmt.Errorf("guard serve: %w", err)
		}
		return sealedUnder(store, root)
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
	keys := memoryrules.Derive(root)
	sealer, err := memoryrules.NewSealer(keys.Seal, rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	store.Key, store.Sealer = keys.Digest, sealer
	return store, nil
}

// subjectsOf is the show and erase service over every place this guard keeps a subject.
func subjectsOf(s serving, runs store.Store, p engineParts) *subjects.Service {
	service := &subjects.Service{Store: runs, Memory: p.memory, Knowledge: p.knowledge, Audit: s.logger}
	if s.clock != nil {
		service.Now = s.clock.Now
	}
	return service
}
