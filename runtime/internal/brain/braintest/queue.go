package braintest

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

// Queue keeps happenings waiting, once per tool and source id, skipping one filed already.
func (p *Picture) Queue(_ context.Context, tenant string, hs []brain.Happening) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	t, queued := p.of(tenant), 0
	for _, h := range hs {
		_, filed := t.filed[sourceOf(h)]
		if filed || slices.ContainsFunc(t.waiting, func(w waiting) bool { return sourceOf(w.h) == sourceOf(h) }) {
			continue
		}
		t.seq++
		t.waiting = append(t.waiting, waiting{seq: t.seq, h: h})
		queued++
	}
	return queued, nil
}

// Take gives one page of the waiting happenings that are not parked, the cursor being the last one given.
func (p *Picture) Take(_ context.Context, tenant, cursor string, limit int) ([]brain.Happening, string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	after, err := offsetOf(cursor)
	if err != nil {
		return nil, "", err
	}
	if limit <= 0 {
		limit = brain.IntakePage
	}
	page, last := []brain.Happening{}, 0
	for _, w := range p.of(tenant).waiting {
		if w.parked || w.seq <= after {
			continue
		}
		if len(page) == limit {
			return page, strconv.Itoa(last), nil
		}
		page, last = append(page, w.h), w.seq
	}
	return page, "", nil
}

// Park keeps a happening that failed to file waiting with its error, out of Take.
func (p *Picture) Park(_ context.Context, tenant string, h brain.Happening, cause error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.of(tenant)
	at := slices.IndexFunc(t.waiting, func(w waiting) bool { return sourceOf(w.h) == sourceOf(h) })
	if at < 0 {
		t.seq++
		t.waiting = append(t.waiting, waiting{seq: t.seq, h: h})
		at = len(t.waiting) - 1
	}
	t.waiting[at].parked, t.waiting[at].cause = true, fmt.Sprint(cause)
	t.waiting[at].attempts++
	return nil
}

// Unhandled gives the happenings no agent handles, by kind and what.
func (p *Picture) Unhandled(_ context.Context, tenant string) ([]brain.Unhandled, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	counted := []brain.Unhandled{}
	for key, count := range p.of(tenant).unhandled {
		counted = append(counted, brain.Unhandled{Kind: key[0], What: key[1], Count: count})
	}
	slices.SortFunc(counted, func(a, b brain.Unhandled) int {
		if a.Kind != b.Kind {
			return compareText(a.Kind, b.Kind)
		}
		return compareText(a.What, b.What)
	})
	return counted, nil
}

func compareText(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Measures gives the picture in counts.
func (p *Picture) Measures(_ context.Context, tenant string, now time.Time) (brain.Measures, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.of(tenant)
	m := brain.Measures{
		ByGroup: map[brain.Group]int{}, ByKindState: map[string]map[string]int{},
		Stuck: len(p.stuck(t, now)), JoinFlags: len(t.joins),
	}
	for _, thing := range t.things {
		m.ByGroup[thing.Group]++
		if m.ByKindState[thing.Kind] == nil {
			m.ByKindState[thing.Kind] = map[string]int{}
		}
		m.ByKindState[thing.Kind][thing.State]++
	}
	for _, count := range t.unhandled {
		m.Unhandled += count
	}
	for _, w := range t.waiting {
		if !w.parked {
			m.Queued++
		}
	}
	return m, nil
}

// Sweep forgets the happenings before a time and their touches, keeping the things.
func (p *Picture) Sweep(_ context.Context, tenant string, before time.Time) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	t, swept := p.of(tenant), 0
	for source, h := range t.filed {
		if h.At.Before(before) {
			delete(t.filed, source)
			delete(t.touches, h.ID)
			swept++
		}
	}
	return swept, nil
}
