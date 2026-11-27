package runlog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// SweepEvery is how often the guard sweeps the run log.
const SweepEvery = time.Hour

// aged reports whether a run that started then is past MaxAge now: 7 days and one second is, 7 days is not.
func (s *Store) aged(started time.Time) bool {
	return s.Now().Sub(started) > MaxAge
}

// Sweep deletes every run older than MaxAge from every environment, off the request path, the retention pattern of
// egret/sources: it keeps going past a deletion that fails and returns the failures joined, with what it deleted.
func (s *Store) Sweep() (int, error) {
	found, err := os.ReadDir(s.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("runlog: listing the run log for the sweep: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	deleted := 0
	var failures []error
	for _, folder := range found {
		if !folder.IsDir() || !envPattern.MatchString(folder.Name()) {
			continue
		}
		stems, err := s.list(folder.Name())
		failures = append(failures, err)
		for _, stem := range stems {
			if started, _, _, _ := parseStem(stem + fileExt); !s.aged(started) {
				continue
			}
			if err := s.remove(folder.Name(), stem); err != nil {
				failures = append(failures, err)
				continue
			}
			deleted++
		}
	}
	return deleted, errors.Join(failures...)
}

// Sweeper sweeps a store once an interval on a clock, so a test moves the clock instead of waiting.
type Sweeper struct {
	Store    *Store
	Clock    seams.Clock
	Interval time.Duration
}

// Every sweeps once an interval until the context ends, handing each failure to onError. A failed sweep is tried again
// at the next interval.
func (w Sweeper) Every(ctx context.Context, onError func(error)) {
	interval := w.Interval
	if interval <= 0 {
		interval = SweepEvery
	}
	for {
		if _, err := w.Store.Sweep(); err != nil && onError != nil {
			onError(err)
		}
		if w.Clock.Sleep(ctx, interval) != nil {
			return
		}
	}
}
