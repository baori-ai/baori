// Package syncs runs knowledge syncs for the operator: a plan that reports before any spend and a one-time go-ahead
// token, then the apply. One sync of a set runs at a time, and every one is audited with counts only.
package syncs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/workerset"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
)

// AuditMessage is the log message of every sync the guard applies.
const AuditMessage = "knowledge.synced"

// ErrUnknownSet refuses a sync of a set no loaded plan searches.
var ErrUnknownSet = errors.New("no loaded agent searches this knowledge set")

// ErrToken refuses an apply whose go-ahead token is unknown, used or for another set.
var ErrToken = errors.New("the go-ahead token is not one this guard gave for this set, or it was used")

// Service plans and applies the syncs of the sets the loaded plans search.
type Service struct {
	Driver  wire.Driver
	Folders fs.FS
	Sets    func(name string) (*plan.Step, bool)
	Pricing func(set *plan.Step) *knowledge.Pricing
	Embed   func(set *plan.Step) knowledge.Embedder
	Sources func(set *plan.Step) []knowledge.Reader
	Audit   *slog.Logger
	// Spend is the month spend record a scheduled sync's embeddings count against. Nil embeds nothing on a schedule.
	Spend store.Spend
	// Now is the time a scheduled sync's spend is recorded at. Nil reads the system clock.
	Now func() time.Time
	// Leases makes a scheduled sync hold its set's store lease too. Nil keeps the lock in this process.
	Leases *Leases
	// Runs records each sync as a run of agent knowledge:<set>. Nil records none.
	Runs store.Store
	// Book keeps the checkpoints of each sync run's documents loop, when the store keeps its documents past a restart.
	// Nil keeps none. With no checkpoint a sync stopped part way starts again from the beginning.
	Book checkpoints.Book
	// Workers lists the guard's workers. On fakes a connection source calls its fake tools on the current one, the
	// worker runs start on. Nil until the guard's engine is built.
	Workers func() ([]workerset.Status, error)

	mu      sync.Mutex
	running map[string]bool
	runIDs  map[string]string
	turns   map[string]*sync.Mutex
	left    map[string]bool
	taken   map[string]bool
	planned map[string]held
}

type held struct {
	set     string
	planned knowledge.Planned
	reRead  *store.ReRead
}

// Planned is a plan's answer: the report, the token its apply needs, and the re-read it makes when the set's
// embedding model changed, whose cost the report shows under the same go-ahead.
type Planned struct {
	Report knowledge.Report `json:"report"`
	Token  string           `json:"token"`
	ReRead *store.ReRead    `json:"reRead,omitempty"`
}

// Applied is an apply's answer: the report it applied, what it did, and whether a re-read switched the set.
type Applied struct {
	// Run is the id of the run the sync was recorded as, empty when the guard keeps no run store.
	Run      string            `json:"run,omitempty"`
	Report   knowledge.Report  `json:"report"`
	Applied  knowledge.Applied `json:"applied"`
	Switched bool              `json:"switched,omitempty"`
}

// Plan reports what a sync of the set would do and gives the token its apply needs. It writes no document; when the
// set's embedding model changed it keeps the planned re-read in the store and reports the copy's reading and cost.
func (s *Service) Plan(ctx context.Context, name string) (Planned, error) {
	set, err := s.lock(name)
	if err != nil {
		return Planned{}, err
	}
	defer s.unlock(name)
	pricing := s.pricingOf(set)
	reRead, err := s.reReadOf(ctx, set, pricing)
	if err != nil {
		return Planned{}, err
	}
	read := readStep(set, reRead)
	planned, err := knowledge.Plan(ctx, s.Driver, read, s.sourcesOf(read), pricing)
	if err != nil {
		return Planned{}, err
	}
	planned.Report.Set = name
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return Planned{}, fmt.Errorf("making the go-ahead token: %w", err)
	}
	token := "sync_" + hex.EncodeToString(random)
	s.mu.Lock()
	if s.planned == nil {
		s.planned = map[string]held{}
	}
	s.planned[token] = held{set: name, planned: planned, reRead: reRead}
	s.mu.Unlock()
	return Planned{Report: planned.Report, Token: token, ReRead: reRead}, nil
}

// Apply applies a planned sync once. With the go-ahead it embeds within the month budget; without it the documents are
// stored for search by words and their passages wait. A re-read that read every document in switches the set.
func (s *Service) Apply(ctx context.Context, name, token string, goAhead bool) (Applied, error) {
	found, ok := s.takePlanned(name, token)
	if !ok {
		return Applied{}, ErrToken
	}
	set, err := s.lock(name)
	if err != nil {
		return Applied{}, err
	}
	defer s.unlock(name)
	run, err := s.begin(name, "operator")
	if err != nil {
		return Applied{}, err
	}
	var embed knowledge.Embedder
	if goAhead && s.Embed != nil {
		embed = s.Embed(set)
	}
	applied, err := s.applyRun(ctx, run, found.planned, embed, nil, 0)
	switched := false
	if err == nil {
		switched, err = s.switchTo(ctx, found, applied)
	}
	event := found.planned.Event(applied)
	if found.reRead != nil {
		event["reReadTo"], event["switched"] = found.reRead.To, switched
	}
	s.audit(ctx, event)
	s.end(run, applied, err)
	return Applied{Run: run.ID, Report: found.planned.Report, Applied: applied, Switched: switched}, err
}

// takePlanned hands back the sync planned under the token for the set and forgets it, so it applies once; a token
// planned for another set is kept and refused.
func (s *Service) takePlanned(name, token string) (held, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found, ok := s.planned[token]
	if !ok || found.set != name {
		return held{}, false
	}
	delete(s.planned, token)
	return found, true
}

// Skipped records a sync that did not start because another sync of the set runs.
func (s *Service) Skipped(ctx context.Context, name string) {
	s.audit(ctx, map[string]any{"set": name, "documents": 0, "outcome": knowledge.OutcomeSkipped})
}

func (s *Service) lock(name string) (*plan.Step, error) {
	set, known := s.Sets(name)
	if !known {
		return nil, fmt.Errorf("%w: %s", ErrUnknownSet, name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[name] {
		return nil, fmt.Errorf("%w: %s", knowledge.ErrSyncing, s.runningSentence(name))
	}
	if s.running == nil {
		s.running = map[string]bool{}
	}
	s.running[name] = true
	return set, nil
}

func (s *Service) unlock(name string) {
	s.mu.Lock()
	delete(s.running, name)
	s.mu.Unlock()
}

func (s *Service) sourcesOf(set *plan.Step) []knowledge.Reader {
	if s.Sources != nil {
		return s.Sources(set)
	}
	readers := []knowledge.Reader{}
	for _, source := range set.Sources {
		if source.Kind == plan.SourceFolder && s.Folders != nil {
			readers = append(readers, knowledge.Folder{FS: s.Folders, Source: source})
		}
	}
	return readers
}

func (s *Service) pricingOf(set *plan.Step) *knowledge.Pricing {
	if s.Pricing == nil {
		return nil
	}
	return s.Pricing(set)
}

func (s *Service) audit(ctx context.Context, value map[string]any) {
	attrs := make([]slog.Attr, 0, len(value))
	for key, one := range value {
		attrs = append(attrs, slog.Any(key, one))
	}
	s.log().LogAttrs(ctx, slog.LevelInfo, AuditMessage, attrs...)
}

func (s *Service) log() *slog.Logger {
	if s.Audit == nil {
		return slog.Default()
	}
	return s.Audit
}
