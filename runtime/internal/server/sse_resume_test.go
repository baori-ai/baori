package server_test

import (
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/stream/pages"
	"github.com/baori-ai/baori/runtime/internal/stream/streamtest"
)

// pagedStore reads events in pages itself and keeps the size of every page asked and every unpaged read.
type pagedStore struct {
	store.Store
	mu      sync.Mutex
	limits  []int
	unpaged int
}

func (p *pagedStore) EventsPage(runID string, from, limit int) ([]events.Event, error) {
	p.mu.Lock()
	p.limits = append(p.limits, limit)
	p.mu.Unlock()
	found, err := p.Store.Events(runID, from)
	return found[:min(limit, len(found))], err
}

func (p *pagedStore) Events(runID string, from int) ([]events.Event, error) {
	p.mu.Lock()
	p.unpaged++
	p.mu.Unlock()
	return p.Store.Events(runID, from)
}

// @obligation AC-80
func TestResumeReadsBoundedPages(t *testing.T) {
	var paged *pagedStore
	s := newSSESite(t, func(inner store.Store) store.Store {
		paged = &pagedStore{Store: inner}
		return paged
	})
	const total = 5000
	s.append(t, "long-run", events.Event{Type: events.TypeRunStarted})
	for range total - 2 {
		step := events.Event{Type: events.TypeStepFinished, RunID: "long-run"}
		if _, err := s.store.AppendEvent("long-run", step); err != nil {
			t.Fatal(err)
		}
	}
	s.append(t, "long-run", events.Event{Type: events.TypeRunFinished})
	client := s.follow(t, "long-run", 0)
	streamtest.Within(t, "the whole run", func() bool { return !client.Open() })
	if seen := client.Seen(); len(seen) != total || seen[total-1].Seq != total {
		t.Fatalf("the resume showed %d events", len(seen))
	}
	paged.mu.Lock()
	defer paged.mu.Unlock()
	if len(paged.limits) < total/pages.Size || paged.unpaged != 0 {
		t.Fatalf("the resume read %d pages and %d unpaged reads", len(paged.limits), paged.unpaged)
	}
	for _, limit := range paged.limits {
		if limit != pages.Size {
			t.Fatalf("a page of %d was asked, want %d", limit, pages.Size)
		}
	}
}
