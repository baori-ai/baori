package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/atsource"
	"github.com/baori-ai/baori/runtime/internal/knowledge/notion/blocks"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
)

// syncsOf is the knowledge sync service over the store searches run on: the sets the loaded plans search, their
// folders read from the project the guard runs in, and their pinned embedding model called only by the guard.
func syncsOf(s serving, plans *server.Plans, p engineParts, sources *liveSources) *syncs.Service {
	if p.knowledge == nil || p.knowledge.Driver == nil {
		return nil
	}
	meaning := p.knowledge.Meaning
	service := &syncs.Service{
		Driver: p.knowledge.Driver, Folders: os.DirFS("."), Audit: s.logger, Spend: p.spend,
		Sets: func(name string) (*plan.Step, bool) { return setIn(plans, name) },
		Pricing: func(set *plan.Step) *knowledge.Pricing {
			model, ok := pinnedOf(meaning, set)
			if !ok {
				return nil
			}
			return &knowledge.Pricing{Model: set.Embedding, Dimensions: model.Dimensions, Cost: model.Cost}
		},
		Embed: func(set *plan.Step) knowledge.Embedder {
			model, ok := pinnedOf(meaning, set)
			if !ok || meaning.Embedders[model.Connection] == nil {
				return nil
			}
			return embedderOf(meaning.Embedders[model.Connection], model)
		},
	}
	if s.clock != nil {
		service.Now = s.clock.Now
	}
	if s.kept != nil && s.kept.kind != storeMemory {
		service.Leases = &syncs.Leases{Store: s.kept.Store, Holder: "guard_" + freshSecret()[:16]}
	}
	if sources != nil {
		sources.driver = p.knowledge.Driver
		service.Sources = sources.readers
		p.knowledge.AtSource = atsource.Searcher{Table: sources.table, Caller: sources.executor}
	}
	return service
}

// liveSources reads a set's folders from the project and, on a live guard, its connection sources through their
// package's source ability, called by the guard alone.
type liveSources struct {
	table    *connections.Table
	executor *connector.Executor
	driver   any
	held     knowledge.HeldMarkers
}

func sourcesOf(s serving, table *connections.Table, tools *connections.Tools) *liveSources {
	if s.options.mode != engine.ModeLive || table == nil {
		return nil
	}
	return &liveSources{table: table, executor: &connector.Executor{
		Source: connector.Source{Table: table, Env: s.env, Logger: s.logger}, Tools: tools,
	}}
}

func (l *liveSources) readers(set *plan.Step) []knowledge.Reader {
	markers, ok := l.driver.(knowledge.Markers)
	if !ok {
		markers = &l.held
	}
	readers := []knowledge.Reader{}
	for _, source := range set.Sources {
		switch connection := l.table.Connections[source.Connection]; {
		case source.Kind == plan.SourceFolder:
			readers = append(readers, knowledge.Folder{FS: os.DirFS("."), Source: source})
		case connection.Source != nil:
			readers = append(readers, blocks.Wrap(knowledge.Connection{
				Source: source, Ability: *connection.Source, Caller: l.executor, Markers: markers,
			}))
		}
	}
	return readers
}

func pinnedOf(meaning *knowledgestep.Meaning, set *plan.Step) (models.Embedding, bool) {
	if meaning == nil || set.Embedding == "" {
		return models.Embedding{}, false
	}
	model, ok := meaning.Models[set.Embedding]
	return model, ok
}

// embedderOf embeds one document's passages in one call and refuses vectors of another size than the pinned model's.
func embedderOf(embedder models.Embedder, model models.Embedding) knowledge.Embedder {
	return func(ctx context.Context, texts []string) ([][]float64, *events.Cost, error) {
		answer := embedder.Embed(ctx, models.EmbedRequest{Model: model.Model, Texts: texts})
		cost := model.Cost(answer.TokensIn)
		if answer.Outcome != models.OutcomeAnswered {
			return nil, cost, fmt.Errorf("the embedding model %s did not answer: %s", model.Model, answer.Reason)
		}
		for _, vector := range answer.Vectors {
			if len(vector) != model.Dimensions {
				return nil, cost, fmt.Errorf("the embedding model %s gave a vector of %d, not %d", model.Model,
					len(vector), model.Dimensions)
			}
		}
		return answer.Vectors, cost, nil
	}
}

// setIn finds a knowledge set a loaded plan searches.
func setIn(plans *server.Plans, name string) (*plan.Step, bool) {
	var found *plan.Step
	for _, agent := range plans.Agents() {
		loaded, err := plans.Lookup(agent.Agent)
		if err != nil {
			continue
		}
		plan.Walk(loaded, func(_ string, step *plan.Step) {
			if step.Kind == plan.KindKnowledge && step.Set == name && found == nil {
				found = step
			}
		})
	}
	return found, found != nil
}

// withRuns records each sync as a run of agent knowledge:<set> in the guard's store (section 8.5), keeps its documents
// loop's checkpoints in the guard's checkpoint book, and has the engine hand a sync run found running to it, so a sync
// whose guard process died goes on from its last checkpoint when the guard starts again.
func withRuns(service *syncs.Service, runs store.Store, book checkpoints.Book, e *engine.Engine) *syncs.Service {
	if service != nil {
		service.Runs, service.Book = runs, book
		e.HandOff(service.Owns)
	}
	return service
}

func doorOf(s serving, held store.Store, fetch door.Fetcher) *door.Door {
	live, public, limiter := s.options.mode == engine.ModeLive, consoleOf(s.options), door.NewStoredLimiter(held)
	return &door.Door{Keys: keys.NewStore(s.options.keys), Limiter: limiter, Live: live, Public: public, Fetch: fetch}
}

// extraOf builds what the guard serves for Egret and the live-update drivers, each off when its settings are not set.
// The run log withholds every secret the secrets reader holds and stops with ctx.
func extraOf(
	ctx context.Context, s serving, held store.Store, hub *events.Hub, e *engine.Engine, in signedIn,
	calls *framewire.Peers, testEnv *framewire.TestEnv,
) (framewire.Wired, error) {
	_, spent := framewire.Shared(keptStoreOf(s))
	var known func() []string
	if s.secrets != nil {
		known = s.secrets.Values
	}
	return framewire.Build(framewire.Inputs{
		Env: s.env, Now: s.clockNow(), Logger: s.logger, Store: held, Hub: hub, Answers: e,
		People: approvers.File{Path: s.options.approvers}, Gate: in.gate, Spent: spent, Fence: fenceTo, Peers: calls,
		TestEnv: testEnv, Secrets: known, Context: ctx,
	})
}

// peersHeld reads the calls between agents once, for both the outbound seam and the inbound route. A broken setting
// gives none here, so framewire.Build reads it again and stops the guard with its sentence.
func peersHeld(s serving) *framewire.Peers {
	held, err := framewire.NewPeers(framewire.Inputs{Env: s.env, Now: s.clockNow(), Logger: s.logger, Fence: fenceTo})
	if err != nil {
		return nil
	}
	return held
}

// keptStoreOf is the store the guard opened, before any wrapper, or none when it keeps nothing.
func keptStoreOf(s serving) store.Store {
	if s.kept == nil {
		return nil
	}
	return s.kept.Store
}

// recordSignIn logs each console sign-in event by kind, issuer and reason.
func recordSignIn(logger *slog.Logger) func(console.Event) {
	return func(e console.Event) {
		logger.Info("console sign-in", slog.String("kind", e.Kind), slog.String("issuer", e.Issuer),
			slog.String("reason", e.Reason))
	}
}
