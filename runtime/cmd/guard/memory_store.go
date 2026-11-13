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
	return engineParts{live: models, spend: spend, memory: remembered, knowledge: known}, err
}

// knowledgeOf is the knowledge store search lines run on. Fakes mode keeps documents for the dev session in the fake
// driver and reads folder sources in from the project the guard runs in, with no key and no model. Live mode has no
// driver until one is configured, so a search there fails with a sentence.
func knowledgeOf(s serving) *knowledgestep.Store {
	if s.options.mode == engine.ModeLive {
		return nil
	}
	return &knowledgestep.Store{Driver: knowledgefake.New(), Name: knowledgefake.Name, Folders: os.DirFS(".")}
}

// liveStoreLater is the sentence of a memory line in live mode, which has no store until run 2 brings the live drivers.
const liveStoreLater = "live mode has no memory store yet, the live store arrives in run 2 of memory and knowledge; " +
	"run in fakes mode until then"

// memoryOf is the memory store memory lines run on. Fakes mode keeps memory for the dev session in the fake driver,
// sealed under a key made for the session that the guard never passes to the worker. Live mode reads its key from
// BAORI_MEMORY_KEY and has no driver yet, so a memory line there fails with a sentence; a plan whose memory keeps
// personal fields is refused at load while the key is unset.
func memoryOf(s serving) (*memorystep.Store, error) {
	if s.options.mode == engine.ModeLive {
		store := &memorystep.Store{NoDriver: liveStoreLater}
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
