package rotation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// The re-lock progress record (FR-56): one memory record of kind crypto-relock in the system tenant.
const (
	SystemTenant   = "system"
	ProgressKind   = "crypto-relock"
	ProgressMemory = "crypto-relock"
	progressField  = "progress"
)

// DefaultBatch is the page size of a sweep that names none; DefaultPause the wait between two pages.
const (
	DefaultBatch = 100
	DefaultPause = 200 * time.Millisecond
)

// ProgressKey is where the sweep keeps its progress.
func ProgressKey() wire.Key {
	return wire.Key{Tenant: SystemTenant, Memory: ProgressMemory, SubjectKind: ProgressKind, SubjectDigest: "-"}
}

// TenantProgress is how far the sweep came in one tenant: the cursor of each memory and kind it is paging, the ones it
// finished, and Done once all are.
type TenantProgress struct {
	Cursors  map[string]string `json:"cursors,omitempty"`
	Finished []string          `json:"finished,omitempty"`
	Done     bool              `json:"done"`
}

// Pending is a re-seal the sweep put to the store but had not yet counted when it last saved: the record's key, the
// version the put gives when it stored, and how many values it sealed again.
type Pending struct {
	Key     wire.Key `json:"key"`
	Version int      `json:"version"`
	Values  int      `json:"values"`
}

// Progress is the sweep's saved state. KeyID is the memory key it moves values to; a newer key starts it again.
// KeyIDs lists every memory key id the stored data still names, for the start-up check (FR-18).
type Progress struct {
	KeyID    cryptojob.KeyID           `json:"keyId"`
	Tenants  map[string]TenantProgress `json:"tenants"`
	Resealed int                       `json:"resealed"`
	Pending  []Pending                 `json:"pending,omitempty"`
	KeyIDs   []cryptojob.KeyID         `json:"keyIds,omitempty"`
	Running  bool                      `json:"running"`
	version  int
}

// LoadProgress reads the progress record; an empty progress when the sweep never ran.
func LoadProgress(ctx context.Context, d wire.Driver) (Progress, error) {
	record, found, err := d.Get(ctx, ProgressKey())
	if err != nil {
		return Progress{}, fmt.Errorf("the re-lock progress cannot be read: %w", err)
	}
	p := Progress{Tenants: map[string]TenantProgress{}}
	if !found {
		return p, nil
	}
	raw, err := json.Marshal(record.Body.Fields[progressField])
	if err == nil {
		err = json.Unmarshal(raw, &p)
	}
	if err != nil {
		return Progress{}, fmt.Errorf("the re-lock progress record is damaged: %w", err)
	}
	if p.Tenants == nil {
		p.Tenants = map[string]TenantProgress{}
	}
	p.version = record.Version
	return p, nil
}

// ErrProgressMoved marks a progress record another sweep changed since this one read it.
var ErrProgressMoved = errors.New("another re-lock sweep saved its progress first")

// save writes the progress over the version this sweep read, so two sweeps never both advance one cursor.
func (p *Progress) save(ctx context.Context, d wire.Driver, now time.Time) error {
	var fields map[string]any
	raw, err := json.Marshal(map[string]any{progressField: p})
	if err == nil {
		err = json.Unmarshal(raw, &fields)
	}
	if err != nil {
		return err
	}
	result, err := d.PutIfVersion(ctx, wire.Put{Key: ProgressKey(), Expected: p.version, Body: wire.Body{
		Fields:   fields,
		Envelope: wire.Envelope{Written: now.UTC(), Run: ProgressKind, Agent: "guard", Trust: map[string]string{}},
	}})
	if err != nil {
		return fmt.Errorf("the re-lock progress cannot be saved: %w", err)
	}
	if result.Outcome != wire.OutcomeStored {
		return ErrProgressMoved
	}
	p.version = result.Version
	return nil
}

// Sweep moves every sealed value of its targets to the newest memory key.
type Sweep struct {
	Driver wire.Driver
	// Ring opens a value under the key its tag names and seals under the current memory key.
	Ring    cryptojob.KeyRing
	Targets []Target
	Now     func() time.Time
	// Batch is the page size; zero reads DefaultBatch.
	Batch int
	// Pause is the wait between two pages, so the sweep never crowds out customer work; zero reads DefaultPause.
	Pause time.Duration
	// Sleep waits; nil waits on a timer, and a test passes one that returns at once.
	Sleep func(ctx context.Context, d time.Duration) error
	Log   *slog.Logger
}

// Result is what one run of the sweep did, counted since the current key's sweep started.
type Result struct {
	KeyID     cryptojob.KeyID
	Resealed  int
	Conflicts int
	Done      bool
}

// Run sweeps until every target is done or an error stops it. It resumes from the saved progress: values re-sealed
// before a stop are counted once, and a value already under the newest key is never sealed again.
func (s *Sweep) Run(ctx context.Context) (Result, error) {
	now := s.Now()
	current, err := s.Ring.Current(now)
	if err != nil {
		return Result{}, err
	}
	p, err := LoadProgress(ctx, s.Driver)
	if err != nil {
		return Result{}, err
	}
	if p.KeyID != current.ID() {
		p = Progress{KeyID: current.ID(), Tenants: map[string]TenantProgress{}, KeyIDs: p.KeyIDs, version: p.version}
	}
	if err := s.settle(ctx, &p); err != nil {
		return Result{}, err
	}
	p.Running = true
	if err := p.save(ctx, s.Driver, now); err != nil {
		return Result{}, err
	}
	conflicts := 0
	for _, t := range s.Targets {
		n, err := s.target(ctx, &p, t)
		conflicts += n
		if err != nil {
			return Result{KeyID: p.KeyID, Resealed: p.Resealed, Conflicts: conflicts}, err
		}
	}
	p.Running = false
	for tenant, tp := range p.Tenants {
		tp.Done = true
		p.Tenants[tenant] = tp
	}
	if err := p.save(ctx, s.Driver, s.Now()); err != nil {
		return Result{}, err
	}
	logSweep(s.Log, "finished", p.KeyID, p.Resealed, conflicts)
	return Result{KeyID: p.KeyID, Resealed: p.Resealed, Conflicts: conflicts, Done: true}, nil
}

// settle counts the re-seals a stopped run put but had not counted: a pending record whose version is the one the
// put gives was stored by it.
func (s *Sweep) settle(ctx context.Context, p *Progress) error {
	for _, pending := range p.Pending {
		record, found, err := s.Driver.Get(ctx, pending.Key)
		if err != nil {
			return err
		}
		if found && record.Version == pending.Version {
			p.Resealed += pending.Values
		}
	}
	p.Pending = nil
	return nil
}

// target pages through one target from its cursor, and gives how many records a customer write won.
func (s *Sweep) target(ctx context.Context, p *Progress, t Target) (int, error) {
	tp := p.Tenants[t.Tenant]
	if tp.Done || slices.Contains(tp.Finished, t.name()) {
		return 0, nil
	}
	if tp.Cursors == nil {
		tp.Cursors = map[string]string{}
	}
	conflicts := 0
	for {
		done, lost, err := s.next(ctx, p, &tp, t)
		conflicts += lost
		if err != nil || done {
			return conflicts, err
		}
		if err := s.sleep(ctx); err != nil {
			return conflicts, err
		}
	}
}

// next sweeps one page of a target and saves the progress after it.
func (s *Sweep) next(ctx context.Context, p *Progress, tp *TenantProgress, t Target) (bool, int, error) {
	page, err := s.Driver.ScanRelock(ctx, wire.RelockScan{
		Tenant: t.Tenant, Memory: t.Memory, Kind: t.Kind, After: tp.Cursors[t.name()], Limit: s.batch(),
	})
	if err != nil {
		return false, 0, err
	}
	stored, lost, err := s.page(ctx, p, page.Records)
	if err != nil {
		return false, lost, err
	}
	p.Resealed += stored
	p.Pending = nil
	if page.Done {
		delete(tp.Cursors, t.name())
		tp.Finished = append(tp.Finished, t.name())
	} else {
		tp.Cursors[t.name()] = page.Next
	}
	p.Tenants[t.Tenant] = *tp
	if err := p.save(ctx, s.Driver, s.Now()); err != nil {
		return false, lost, err
	}
	logSweep(s.Log, "page", p.KeyID, stored, lost)
	return page.Done, lost, nil
}

type resealedRecord struct {
	record wire.Record
	body   wire.Body
	values int
}

// page re-seals the records of one page. It first saves them as pending, so a stop between a put and the next save
// still counts each put once. Each put expects the version read, so a customer write since wins.
func (s *Sweep) page(ctx context.Context, p *Progress, records []wire.Record) (int, int, error) {
	now := s.Now()
	var work []resealedRecord
	for _, record := range records {
		body, n, err := reseal(record, s.Ring, p.KeyID, now)
		if err != nil {
			return 0, 0, err
		}
		if n > 0 {
			work = append(work, resealedRecord{record: record, body: body, values: n})
			p.Pending = append(p.Pending, Pending{Key: record.Key, Version: record.Version + 1, Values: n})
		}
	}
	if len(work) == 0 {
		return 0, 0, nil
	}
	if err := p.save(ctx, s.Driver, now); err != nil {
		return 0, 0, err
	}
	stored, lost := 0, 0
	for _, w := range work {
		result, err := s.Driver.PutIfVersion(ctx, wire.Put{
			Key: w.record.Key, Expected: w.record.Version, Expires: w.record.Expires, Body: w.body,
		})
		if err != nil {
			return stored, lost, err
		}
		if result.Outcome == wire.OutcomeStored {
			stored += w.values
		} else {
			lost++
		}
	}
	return stored, lost, nil
}

func (s *Sweep) batch() int {
	if s.Batch > 0 {
		return min(s.Batch, wire.MaxRelockLimit)
	}
	return DefaultBatch
}

func (s *Sweep) sleep(ctx context.Context) error {
	pause := s.Pause
	if pause <= 0 {
		pause = DefaultPause
	}
	if s.Sleep != nil {
		return s.Sleep(ctx, pause)
	}
	timer := time.NewTimer(pause)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// logSweep writes one line of the sweep: the event, the key id and counts, nothing else.
func logSweep(log *slog.Logger, event string, id cryptojob.KeyID, resealed, conflicts int) {
	if log == nil {
		return
	}
	log.Info("crypto relock", "event", event, "keyId", string(id), "resealed", resealed, "conflicts", conflicts)
}
