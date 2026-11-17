// Package spend keeps the month spend record: an append-only JSON lines file, one per project, with each entry keyed by
// agent and UTC calendar month. Every write is flushed to disk before the run goes on. One writer lock serialises
// writes in this process and a lock file beside the record serialises them across processes; before it decides, a
// book counts the lines other guards appended. The record is indexed by agent and month when it loads, so a budget
// check reads only the current month. With no file it is the memory form the tests use.
package spend

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// keptMonths is how many calendar months the record keeps; older ones are pruned when it loads.
const keptMonths = 12

// month is one agent's month as the index holds it.
type month struct {
	settled scope.Tally
	open    map[string]store.SpendEntry
	done    map[string]bool
	steps   int
	time    time.Duration
}

func (m *month) total() store.MonthTotal {
	tally := m.settled
	for _, held := range m.open {
		tally.Add(held.Cost)
	}
	return store.MonthTotal{Cost: tally.Total(), Steps: m.steps, Time: m.time}
}

// Book is the spend record and its index.
type Book struct {
	mu     sync.Mutex
	index  map[string]*month
	file   *os.File
	broken error
	shared shared
	owner  owner
}

var _ store.Spend = (*Book)(nil)

// NewMemory returns a record held in memory only.
func NewMemory() *Book {
	return &Book{index: map[string]*month{}}
}

func key(agent, name string) string {
	return agent + "\x00" + name
}

// Reserve records a reservation when it fits the month, under the one writer lock.
func (b *Book) Reserve(e store.SpendEntry, fits func(store.MonthTotal) bool) (store.MonthTotal, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	release, err := b.ready()
	if err != nil {
		return store.MonthTotal{}, false, err
	}
	defer release()
	total := b.at(e.Agent, e.Month).total()
	if !fits(total) {
		return total, false, nil
	}
	e.Kind, e.Owner = store.SpendReserve, b.owner.id
	return total, true, b.write(e)
}

// Append records one entry under the one writer lock.
func (b *Book) Append(e store.SpendEntry) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	release, err := b.ready()
	if err != nil {
		return err
	}
	defer release()
	return b.write(e)
}

// Month reads one agent's month.
func (b *Book) Month(agent, name string) (store.MonthTotal, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.broken != nil {
		return store.MonthTotal{}, b.broken
	}
	found, ok := b.index[key(agent, name)]
	if !ok {
		return store.MonthTotal{}, nil
	}
	return found.total(), nil
}

func (b *Book) at(agent, name string) *month {
	found, ok := b.index[key(agent, name)]
	if !ok {
		found = &month{open: map[string]store.SpendEntry{}, done: map[string]bool{}}
		b.index[key(agent, name)] = found
	}
	return found
}

// ready refuses a broken record, or takes the lock across processes and catches up with the other guards' lines.
func (b *Book) ready() (func(), error) {
	if b.broken != nil {
		return nil, b.broken
	}
	return b.hold()
}

// write flushes an entry to disk, then counts it.
func (b *Book) write(e store.SpendEntry) error {
	e.Format = store.SpendFormat
	if b.file != nil {
		line, err := json.Marshal(e)
		if err == nil {
			err = b.appendLine(append(line, '\n'))
		}
		if err != nil {
			return fmt.Errorf("writing the spend record: %w", err)
		}
	}
	b.count(e)
	return nil
}

// count adds one entry to the index. A settle or release for a call already settled or released is ignored, so a
// call never counts twice.
func (b *Book) count(e store.SpendEntry) {
	m := b.at(e.Agent, e.Month)
	if (e.Kind == store.SpendSettle || e.Kind == store.SpendRelease) && e.Call != "" {
		if m.done[e.Call] {
			return
		}
		m.done[e.Call] = true
	}
	switch e.Kind {
	case store.SpendReserve:
		m.open[e.Call] = e
	case store.SpendSettle:
		delete(m.open, e.Call)
		m.settled.Add(e.Cost)
	case store.SpendRelease:
		delete(m.open, e.Call)
	case store.SpendStep:
		m.steps++
	case store.SpendTime:
		m.time += time.Duration(e.Millis) * time.Millisecond
	}
}

// Close closes the file and its lock.
func (b *Book) Close() error {
	if b.file == nil {
		return nil
	}
	return errors.Join(b.file.Close(), b.shared.lock.Close(), b.owner.release(b.shared.path))
}

// Open loads the record at a path, creating it when missing. A torn last line is skipped and truncated with a warning;
// reservations an earlier guard left open settle at their worst case, as an estimate, unless the guard that took them
// is still open; months older than the last twelve
// are pruned. An entry of an unknown format version leaves the record unreadable, so every budget check reads it as
// reached. It loads under the lock every guard on the same file takes.
func Open(path string, now time.Time, logger *slog.Logger) (*Book, error) {
	held, err := openLock(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unlockFile(held) }()
	b, err := load(path, now, logger)
	if err != nil || b.file == nil {
		_ = held.Close()
		return b, err
	}
	b.shared.lock = held
	b.owner, err = claimOwner(path)
	if err != nil {
		return nil, errors.Join(err, b.file.Close(), held.Close())
	}
	return b, nil
}

func load(path string, now time.Time, logger *slog.Logger) (*Book, error) {
	b := NewMemory()
	b.shared = shared{path: path, logger: logger, write: writeSynced}
	entries, good, err := read(path, logger)
	if errors.Is(err, store.ErrSpendUnreadable) {
		b.broken = err
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	kept := pruned(entries, now)
	if len(kept) != len(entries) {
		if err := rewrite(path, kept); err != nil {
			return nil, err
		}
		good = -1
	}
	if err := b.attach(path, good); err != nil {
		return nil, err
	}
	for _, e := range kept {
		if e.Format != store.SpendFormat {
			b.broken = fmt.Errorf("%w: %s holds format %d, and this guard reads format %d", store.ErrSpendUnreadable,
				path, e.Format, store.SpendFormat)
			return b, nil
		}
		b.count(e)
	}
	return b, b.settleOpen(now)
}

// attach opens the file for appending, cutting it to the length of its whole lines first when one was torn.
func (b *Book) attach(path string, good int64) error {
	file, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err == nil && good >= 0 {
		err = file.Truncate(good)
	}
	var info os.FileInfo
	if err == nil {
		info, err = file.Stat()
	}
	if err != nil {
		return fmt.Errorf("opening the spend record: %w", err)
	}
	b.file, b.shared.offset = file, info.Size()
	return nil
}

// settleOpen closes at its worst case every reservation a guard that is no longer open left behind. A reservation
// whose guard is still open stays live, so that guard's own settle or release counts once.
func (b *Book) settleOpen(now time.Time) error {
	open := []store.SpendEntry{}
	for _, m := range b.index {
		for _, held := range m.open {
			if ownerGone(b.shared.path, held.Owner) {
				open = append(open, held)
			}
		}
	}
	slices.SortFunc(open, func(a, c store.SpendEntry) int { return a.At.Compare(c.At) })
	for _, held := range open {
		held.Kind, held.Estimate, held.At = store.SpendSettle, true, now
		if err := b.write(held); err != nil {
			return err
		}
	}
	return nil
}
