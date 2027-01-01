package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/pinwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/mail"
	"github.com/baori-ai/baori/runtime/internal/connector/statements"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/guardsync"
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
	sources.attach(plans, service, p.knowledge)
	return service
}

// liveSources reads a set's folders from the project and its connection sources through their package's source
// ability: on a live guard called by the guard alone, on fakes through the worker's fake tools
// (guardsync.WorkerSource), so both modes sort documents with the same sync code.
type liveSources struct {
	table    *connections.Table
	executor *connector.Executor
	fakes    *guardsync.WorkerSource
	driver   any
	held     knowledge.HeldMarkers
}

// sourcesOf gives a live guard the executor that reaches each connection source, and a fakes guard the worker
// source, which builds nothing that reaches the far side (RL-bf60).
func sourcesOf(s serving, table *connections.Table, tools *connections.Tools) *liveSources {
	if table == nil {
		return nil
	}
	if s.options.Mode != engine.ModeLive {
		return &liveSources{table: table, fakes: &guardsync.WorkerSource{Dial: guardsync.DialWorker}}
	}
	return &liveSources{table: table, executor: &connector.Executor{
		Source: connector.Source{Table: table, Env: s.env, Logger: s.logger}, Tools: tools,
	}}
}

// attach makes the sources the sync service's: the store's markers, and on a live guard the store's search at the
// source. A fakes guard's worker source is given the plans that name each set's knowledge step and the sync service
// that is told the guard's workers.
func (l *liveSources) attach(plans *server.Plans, service *syncs.Service, known *knowledgestep.Store) {
	if l == nil {
		return
	}
	l.driver = known.Driver
	service.Sources = l.readers
	if l.fakes != nil {
		l.fakes.Plans, l.fakes.Service = plans, service
		return
	}
	known.AtSource = atsource.Searcher{Table: l.table, Caller: l.executor}
}

// callerOf is what one set's connection sources call their tools through: the live executor, or on fakes the worker
// source bound to the set.
func (l *liveSources) callerOf(set *plan.Step) knowledge.SourceCaller {
	if l.fakes != nil {
		return guardsync.SetCaller{Source: l.fakes, Set: set.Set}
	}
	return l.executor
}

func (l *liveSources) readers(set *plan.Step) []knowledge.Reader {
	markers, ok := l.driver.(knowledge.Markers)
	if !ok {
		markers = &l.held
	}
	readers, caller := []knowledge.Reader{}, l.callerOf(set)
	for _, source := range set.Sources {
		switch connection := l.table.Connections[source.Connection]; {
		case source.Kind == plan.SourceFolder:
			readers = append(readers, knowledge.Folder{FS: os.DirFS("."), Source: source})
		case connection.Source != nil:
			readers = append(readers, blocks.Wrap(knowledge.Connection{
				Source: source, Ability: *connection.Source, Caller: caller, Markers: markers,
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
	found := guardsync.KnowledgeStepOf(plans, name)
	return found.Step, found.Step != nil
}

// withRuns records each sync as a run of agent knowledge:<set> in the guard's store (section 8.5), keeps its documents
// loop's checkpoints in the guard's checkpoint book, and has the engine hand a sync run found running to it, so a sync
// whose guard process died goes on from its last checkpoint when the guard starts again.
func withRuns(service *syncs.Service, runs store.Store, book checkpoints.Book, e *engine.Engine) *syncs.Service {
	if service != nil {
		service.Runs, service.Book, service.Workers = runs, book, e.Workers
		e.HandOff(service.Owns)
	}
	return service
}

// handing has the engine give each run that started on another version of the function to that version, after the
// knowledge syncs took theirs. Off Lambda no version is named, so every run goes on here.
func handing(s serving, e *engine.Engine, service *syncs.Service) *syncs.Service {
	if versions := versionsOf(s, e); versions.Own.FunctionVersion != "" {
		if service != nil {
			versions.Next = service.Owns
		}
		e.HandOff(versions.Owns)
		e.KeepTo(versions.Elsewhere)
	}
	return service
}

func versionsOf(s serving, e *engine.Engine) keyedwire.Versions {
	if s.kept == nil {
		return keyedwire.Versions{}
	}
	return keyedwire.Versions{
		Own: storewire.OriginOf(envOf(s), s.kept.schema), Engine: e, Runs: storeOf(s), Clock: s.clock, Logger: s.logger,
		Invoke: keyedwire.VersionInvoker(envOf(s), keyRegion, s.clock), Pulled: pinwire.Pulled(s.kept.Store),
	}
}

func doorOf(s serving, held store.Store, fetch door.Fetcher) *door.Door {
	live, public, limiter := s.options.Mode == engine.ModeLive, consoleOf(s.options), door.NewStoredLimiter(held)
	return &door.Door{Keys: keys.NewStore(s.options.Keys), Limiter: limiter, Live: live, Public: public, Fetch: fetch}
}

// extraOf builds what the guard serves for Egret and the live-update drivers, each off when its settings are not set.
// The run log withholds every secret the secrets reader holds and stops with ctx. The email confirm page takes its
// token stylesheet from the built view folder, where the view build leaves a copy of @baori/tokens' tokens.css.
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
		People: approvers.File{Path: s.options.Approvers}, Gate: in.gate, Spent: spent, Fence: fenceTo, Peers: calls,
		TestEnv: testEnv, Secrets: known, Context: ctx, Tokens: viewOf(s.options.View),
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

// connectorOf builds, for a live guard, what calls the connector tools: the mcp tools, each connection held against
// its pins at start, and the API description and package tools the executor expresses. The key is read here, from the
// guard's environment, only when a call is made, never by the worker. On a test environment, mail goes only inside the
// reach and the rest is held (testEnv; nil on production). On fakes nothing is built or reached.
func connectorOf(
	ctx context.Context, s serving, table *connections.Table, tools *connections.Tools, calls *framewire.Peers,
	testEnv *framewire.TestEnv,
) engine.Connector {
	if s.options.Mode != engine.ModeLive {
		return nil
	}
	source := connector.Source{Table: table, Env: s.env, Logger: s.logger, Fence: s.fence}
	if held := signInsOf(s, table); held != nil {
		source.Tokens = held
	}
	return &connector.Live{
		MCP: connector.Pinned(ctx, source, tools), HTTP: &connector.Executor{Source: source, Tools: tools},
		Mail:       testEnv.Wrap(&mail.Executor{Source: source, Tools: tools}),
		Statements: &statements.Executor{Source: source, Tools: tools},
		MySQL:      &statements.MySQL{Source: source, Tools: tools}, Peers: calls.Seam(table),
	}
}

// hintFetcher reads the item a hint notice names with its route's fetch tool, a compiled read tool, through the live
// connector. On fakes it reads none, so a notice is keyed on its id alone.
func hintFetcher(live engine.Connector, tools *connections.Tools) door.Fetcher {
	if live == nil {
		return nil
	}
	return func(ctx context.Context, route entries.Route, input any) (any, error) {
		name := route.Signing.Connection + "/" + route.Signing.Fetch
		tool, found := tools.Find(name)
		if !found || tool.Access != "read" {
			return nil, fmt.Errorf("the fetch tool %s is not a compiled read tool. Run baori build again", name)
		}
		return live.Call(ctx, tool, input)
	}
}

// reachOf lists, for a live guard, the connector tools the executor expresses and their hosts, from the same answer
// guard tools gives. On fakes a run reaches nothing.
func reachOf(s serving, table *connections.Table, tools *connections.Tools) []server.Reach {
	if s.options.Mode != engine.ModeLive || tools == nil {
		return nil
	}
	reach := []server.Reach{}
	for _, line := range connector.Callable(table, tools) {
		if line.Live {
			reach = append(reach, server.Reach{Tool: line.Tool, Hosts: line.Hosts})
		}
	}
	return reach
}
