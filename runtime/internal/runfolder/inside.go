package runfolder

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
)

// Inside is a run folder in the process, for --store memory: it goes with the process.
type Inside struct {
	mu   sync.Mutex
	runs map[string]map[string][]byte
}

// NewInside gives an empty run folder in the process.
func NewInside() *Inside {
	return &Inside{runs: map[string]map[string][]byte{}}
}

// Put keeps a copy of the file under the run.
func (f *Inside) Put(_ context.Context, run, name string, data []byte) error {
	if err := Check(run, name); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.runs[run] == nil {
		f.runs[run] = map[string][]byte{}
	}
	f.runs[run][name] = slices.Clone(data)
	return nil
}

// Get gives a copy of the file.
func (f *Inside) Get(_ context.Context, run, name string) ([]byte, error) {
	if err := Check(run, name); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.runs[run][name]
	if !ok {
		return nil, fmt.Errorf("%s of run %s: %w", name, run, ErrNotFound)
	}
	return slices.Clone(data), nil
}

// List gives the run's file names, sorted.
func (f *Inside) List(_ context.Context, run string) ([]string, error) {
	if err := CheckRun(run); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(maps.Keys(f.runs[run])), nil
}

// Remove forgets one file of the run.
func (f *Inside) Remove(_ context.Context, run, name string) error {
	if err := Check(run, name); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.runs[run], name)
	return nil
}

// RemoveRun forgets every file of the run.
func (f *Inside) RemoveRun(_ context.Context, run string) error {
	if err := CheckRun(run); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.runs, run)
	return nil
}
