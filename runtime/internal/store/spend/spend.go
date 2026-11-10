// Package spend keeps the month spend record: an append-only JSON lines file, one per project, with each entry keyed by
// agent and UTC calendar month. Every write is flushed to disk before the run goes on, one writer lock serialises
// them, and the record is indexed by agent and month when it loads, so a budget check reads only the current month.
// With no file it is the memory form the tests use.
package spend

import (
	"bytes"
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
	if b.broken != nil {
		return store.MonthTotal{}, false, b.broken
	}
	total := b.at(e.Agent, e.Month).total()
	if !fits(total) {
		return total, false, nil
	}
	e.Kind = store.SpendReserve
	return total, true, b.write(e)
}

// Append records one entry under the one writer lock.
func (b *Book) Append(e store.SpendEntry) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.broken != nil {
		return b.broken
	}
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
		found = &month{open: map[string]store.SpendEntry{}}
		b.index[key(agent, name)] = found
	}
	return found
}

// write flushes an entry to disk, then counts it.
func (b *Book) write(e store.SpendEntry) error {
	e.Format = store.SpendFormat
	if b.file != nil {
		if err := flushed(b.file, e); err != nil {
			return fmt.Errorf("writing the spend record: %w", err)
		}
	}
	b.count(e)
	return nil
}

// flushed writes one entry as a line and syncs it to disk.
func flushed(file *os.File, e store.SpendEntry) error {
	line, err := json.Marshal(e)
	if err == nil {
		_, err = file.Write(append(line, '\n'))
	}
	if err == nil {
		err = file.Sync()
	}
	return err
}

func (b *Book) count(e store.SpendEntry) {
	m := b.at(e.Agent, e.Month)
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

// Close closes the file.
func (b *Book) Close() error {
	if b.file == nil {
		return nil
	}
	return b.file.Close()
}

// Open loads the record at a path, creating it when missing. A torn last line is skipped and truncated with a warning;
// reservations an earlier guard left open settle at their worst case, as an estimate; months older than the last twelve
// are pruned. An entry of an unknown format version leaves the record unreadable, so every budget check reads it as
// reached.
func Open(path string, now time.Time, logger *slog.Logger) (*Book, error) {
	b := NewMemory()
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
	if err != nil {
		return fmt.Errorf("opening the spend record: %w", err)
	}
	b.file = file
	return nil
}

// settleOpen closes every reservation an earlier guard left open at its worst case.
func (b *Book) settleOpen(now time.Time) error {
	open := []store.SpendEntry{}
	for _, m := range b.index {
		for _, held := range m.open {
			open = append(open, held)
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

// read gives every whole entry and the length of the whole lines, or -1 when nothing was torn. Only the last line can
// be torn by a crash; a broken line before it leaves the record unreadable.
func read(path string, logger *slog.Logger) ([]store.SpendEntry, int64, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return nil, -1, nil
	}
	if err != nil {
		return nil, -1, fmt.Errorf("reading the spend record: %w", err)
	}
	entries := []store.SpendEntry{}
	var offset int64
	for len(data) > 0 {
		end := bytes.IndexByte(data, '\n')
		var e store.SpendEntry
		if end < 0 || json.Unmarshal(data[:end], &e) != nil {
			if end < 0 || end == len(data)-1 {
				logger.Warn("the spend record's last line was torn, so it is skipped and cut",
					slog.String("path", path), slog.Int64("offset", offset))
				return entries, offset, nil
			}
			return nil, -1, fmt.Errorf("%w: %s has a broken line at byte %d", store.ErrSpendUnreadable, path, offset)
		}
		entries = append(entries, e)
		offset += int64(end) + 1
		data = data[end+1:]
	}
	return entries, -1, nil
}

func pruned(entries []store.SpendEntry, now time.Time) []store.SpendEntry {
	oldest := store.MonthOf(time.Date(now.UTC().Year(), now.UTC().Month()-keptMonths+1, 1, 0, 0, 0, 0, time.UTC))
	kept := make([]store.SpendEntry, 0, len(entries))
	for _, e := range entries {
		if e.Month >= oldest {
			kept = append(kept, e)
		}
	}
	return kept
}

// rewrite replaces the record with the kept entries through a temporary file and a rename.
func rewrite(path string, kept []store.SpendEntry) error {
	temp := path + ".tmp"
	file, err := os.OpenFile(filepath.Clean(temp), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	for _, e := range kept {
		if err == nil {
			err = flushed(file, e)
		}
	}
	if file != nil {
		err = errors.Join(err, file.Close())
	}
	if err == nil {
		err = os.Rename(temp, path)
	}
	if err != nil {
		return fmt.Errorf("pruning the spend record: %w", err)
	}
	return nil
}
