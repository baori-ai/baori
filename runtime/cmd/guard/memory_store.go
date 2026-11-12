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

// memoryOf is the memory store memory lines run on. Fakes mode keeps memory for the dev session in the fake driver,
// sealed under a key made for the session that the guard never passes to the worker. Live mode reads its key from
// BAORI_MEMORY_KEY and has no driver until one is configured, so a memory line there fails with a sentence.
func memoryOf(s serving) (*memorystep.Store, error) {
	if s.options.mode == engine.ModeLive {
		if s.env(memoryrules.KeyEnv) == "" {
			return nil, nil
		}
		if _, err := memoryrules.LiveKey(s.env); err != nil {
			return nil, fmt.Errorf("guard serve: %w", err)
		}
		return nil, nil
	}
	key, err := memoryrules.SessionKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	sealer, err := memoryrules.NewSealer(key, rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	return &memorystep.Store{Driver: fake.New(), Name: fake.Name, Key: key, Sealer: sealer}, nil
}

// subjectsOf is the show and erase service over every place this guard keeps a subject.
func subjectsOf(s serving, runs store.Store, p engineParts) *subjects.Service {
	service := &subjects.Service{Store: runs, Memory: p.memory, Knowledge: p.knowledge, Audit: s.logger}
	if s.clock != nil {
		service.Now = s.clock.Now
	}
	return service
}
