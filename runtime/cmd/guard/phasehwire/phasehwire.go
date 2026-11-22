// Package phasehwire wires phase H into the running guard (FR-27): the learning hooks layer around every memory and
// knowledge driver the guard opens, the inbox answers wrapper as the run database of the engine and the server, the
// built-in baori connection with Momo's and the Brain's tools reached through the ordinary tool path, the subject parts
// of every version 14 table, and the routes of the learned list, the Momo switch, the briefs, the Jira shipped
// webhook, the Brain inputs and the See board, each mounted with Server.Mount. Nothing here calls a model.
package phasehwire

import (
	"context"
	"database/sql"
	"errors"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire/homes"
	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/apply"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/versiontable"
)

// Tables is a durable store's table parts, sqlstore.Store's TableParts.
type Tables interface {
	TableParts() (*sql.DB, func(context.Context, bool, func(*sql.Tx) error) error, func(string) string)
}

// ErrNoTables refuses phase H on a guard whose store keeps no version 14 tables.
var ErrNoTables = errors.New("phase H needs a durable store with the version 14 tables")

// Inputs is what the guard gives the wiring.
type Inputs struct {
	// Tables is the durable store's table parts; nil wires nothing, as on --store memory.
	Tables    Tables
	Store     store.Store
	Memory    *memorystep.Store
	Knowledge *knowledgestep.Store
	Live      Caller
	Tools     *connections.Tools
	People    approvers.File
	Learning  learning.Settings
	Brain     brain.Settings
	// Usage is where each knowledge set lives (.baori/usage.json); Driver names each connection's driver.
	Usage  homes.Usage
	Driver func(connection string) string
	// Env reads the guard's settings: Momo's licence reads the permission snapshot the Egret connector holds by them.
	Env func(string) string
	// Dev is set only under baori dev, the one place Momo runs without a licence grant (licence.ModeDev).
	Dev bool
	// Limits gives an agent's live limits for the apply guard; nil holds every agent to none.
	Limits func(ctx context.Context, tenant, agent string) (apply.Limits, error)
	// Agents names the agents the guard serves.
	Agents func() []string
	// MemoryRoot is the memory digest key the picture's tenant keys derive from; Sealer seals them for the keyring.
	MemoryRoot []byte
	Sealer     *memory.Sealer
	Tenant     string
	Clock      func() time.Time
	IDs        func() string
}

// Wired is phase H wired: the layer, the wrapped run database, the registry, the tool table and caller the engine
// takes, the subject parts, and the routes Mount mounts.
type Wired struct {
	Layer    *hooks.Hooked
	Versions *versiontable.Versions
	Store    store.Store
	Registry *builtin.Registry
	Tools    *connections.Tools
	Caller   Router
	Parts    []hooks.SubjectPart
	homes    []hooks.SubjectPart
	in       Inputs
	d        learntable.Dialect
	momo     momo
	picture  pictured
	running  atomic.Pointer[Running]
	replays  engine.Options
}

func (in Inputs) now() time.Time {
	return in.Clock()
}

// Wire wires phase H over the guard's store, its memory and knowledge stores and its tools. The memory and knowledge
// stores get the hooks layer's drivers in place.
func Wire(in Inputs) (*Wired, error) {
	if in.Tables == nil {
		return nil, ErrNoTables
	}
	if in.Clock == nil {
		in.Clock = time.Now
	}
	db, tx, q := in.Tables.TableParts()
	w := &Wired{in: in, d: learntable.Dialect{DB: db, Tx: tx, Q: q}, Versions: versiontable.Of(in.Tables)}
	if err := w.home(); err != nil {
		return nil, err
	}
	w.hook()
	w.Registry = builtin.New()
	if err := errors.Join(w.wireMomo(), w.wirePicture()); err != nil {
		return nil, err
	}
	w.Tools = WithBuiltins(in.Tools, w.Registry)
	w.Caller = Router{Builtin: w.Registry, Live: in.Live}
	w.Parts = append([]hooks.SubjectPart{
		versiontable.Part{Versions: w.Versions},
		CasePart{D: w.d},
		BrainPart{D: w.d, Keys: w.picture.keys, Settings: in.Brain},
	}, w.homes...)
	return w, nil
}

// home puts each knowledge set homed on a connection in its home, under the hooks layer, and keeps the homes as one
// more subject part.
func (w *Wired) home() error {
	if w.in.Knowledge == nil {
		return nil
	}
	homed, err := homes.Wrap(w.in.Knowledge.Driver, homes.Deps{
		Usage: w.in.Usage, Driver: w.in.Driver, Tools: w.in.Tools, Live: w.in.Live, Now: w.in.Clock,
	})
	w.in.Knowledge.Driver = homed
	if part, homesSets := homes.PartOf(homed); homesSets {
		w.homes = []hooks.SubjectPart{part}
	}
	return err
}

// hook puts the hooks layer around the memory and knowledge drivers.
func (w *Wired) hook() {
	memoryDriver, knowledgeDriver := w.memoryDriver(), w.knowledgeDriver()
	w.Layer = hooks.New(memoryDriver, knowledgeDriver, w.Versions, w.in.Clock)
	if memoryDriver != nil {
		w.in.Memory.Driver = w.Layer.MemoryDriver()
	}
	if knowledgeDriver != nil {
		w.in.Knowledge.Driver = w.Layer.KnowledgeDriver()
	}
}
