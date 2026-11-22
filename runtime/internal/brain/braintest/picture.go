// Package braintest holds the in-memory Picture and the one conformance suite every Picture passes: this fake and
// the run database's picture tables alike.
package braintest

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

type waiting struct {
	seq      int
	h        brain.Happening
	parked   bool
	cause    string
	attempts int
}

type held struct {
	things     map[string]*brain.Thing
	order      []string
	keys       map[string]string
	filed      map[string]brain.Happening
	touches    map[string][]string
	waiting    []waiting
	unhandled  map[[2]string]int
	joins      map[string]bool
	seq, count int
}

// Picture is the picture held in this process, by tenant, under one lock.
type Picture struct {
	mu       sync.Mutex
	settings brain.Settings
	tenants  map[string]*held
}

// NewPicture gives an empty picture of the kinds the settings name.
func NewPicture(settings brain.Settings) *Picture {
	return &Picture{settings: settings, tenants: map[string]*held{}}
}

var _ brain.Picture = (*Picture)(nil)

func (p *Picture) of(tenant string) *held {
	if p.tenants[tenant] == nil {
		p.tenants[tenant] = &held{
			things: map[string]*brain.Thing{}, keys: map[string]string{}, filed: map[string]brain.Happening{},
			touches: map[string][]string{}, unhandled: map[[2]string]int{}, joins: map[string]bool{},
		}
	}
	return p.tenants[tenant]
}

func sourceOf(h brain.Happening) string {
	return h.Tool + "\x00" + h.SourceID
}

func keyOf(k brain.Key) string {
	return k.Name + "\x00" + k.Value
}

func (p *Picture) check(touch brain.Touch) error {
	kind, known := p.settings.Kinds[touch.Kind]
	if !known {
		return fmt.Errorf("%w: %q", brain.ErrUnknownKind, touch.Kind)
	}
	if touch.State != "" && !slices.Contains(kind.States, touch.State) {
		return fmt.Errorf("%w: %q of %q", brain.ErrUnknownState, touch.State, touch.Kind)
	}
	if touch.Holder != nil && !slices.Contains([]string{brain.HolderAgent, brain.HolderPerson, brain.HolderNobody},
		touch.Holder.Kind) {
		return fmt.Errorf("%w: %q", brain.ErrBadHolder, touch.Holder.Kind)
	}
	return nil
}

// File files a happening once per tool and source id.
func (p *Picture) File(_ context.Context, tenant string, h brain.Happening) (brain.Filed, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, touch := range h.Touches {
		if err := p.check(touch); err != nil {
			return brain.Filed{}, err
		}
	}
	t := p.of(tenant)
	if before, found := t.filed[sourceOf(h)]; found {
		return brain.Filed{Happening: before.ID, Things: slices.Clone(t.touches[before.ID]), Duplicate: true}, nil
	}
	t.count++
	if h.ID == "" {
		h.ID = "happening-" + strconv.Itoa(t.count)
	}
	filed := brain.Filed{Happening: h.ID}
	for _, touch := range h.Touches {
		p.touch(t, h, touch, &filed)
	}
	t.filed[sourceOf(h)], t.touches[h.ID] = h, filed.Things
	t.waiting = slices.DeleteFunc(t.waiting, func(w waiting) bool { return sourceOf(w.h) == sourceOf(h) })
	if h.Handler == "" {
		kind := ""
		if len(h.Touches) > 0 {
			kind = h.Touches[0].Kind
		}
		t.unhandled[[2]string{kind, h.What}]++
	}
	return filed, nil
}

func (p *Picture) touch(t *held, h brain.Happening, touch brain.Touch, filed *brain.Filed) {
	matches := []string{}
	for _, key := range touch.Keys {
		if id, found := t.keys[keyOf(key)]; found && !slices.Contains(matches, id) {
			matches = append(matches, id)
		}
	}
	slices.SortFunc(matches, func(a, b string) int { return slices.Index(t.order, a) - slices.Index(t.order, b) })
	switch len(matches) {
	case 0:
		filed.Things = append(filed.Things, p.create(t, h, touch))
		filed.Created++
	case 1:
		update(t, h, touch, t.things[matches[0]])
		filed.Things = append(filed.Things, matches[0])
	default:
		first := t.things[matches[0]]
		for _, other := range matches[1:] {
			first.Links = append(first.Links, other)
			t.things[other].Links = append(t.things[other].Links, first.ID)
			t.joins[first.ID], t.joins[other] = true, true
			filed.JoinFlags = append(filed.JoinFlags, other)
			filed.Linked++
		}
		filed.Things = append(filed.Things, matches...)
	}
}

func (p *Picture) create(t *held, h brain.Happening, touch brain.Touch) string {
	kind := p.settings.Kinds[touch.Kind]
	thing := &brain.Thing{
		ID: "thing-" + strconv.Itoa(len(t.order)+1), Group: kind.Group, Kind: touch.Kind, State: touch.State,
		Holder: brain.Holder{Kind: brain.HolderNobody}, Since: h.At, DataClass: brain.ClassInternal, Updated: h.At,
	}
	if thing.State == "" {
		thing.State = kind.States[0]
	}
	if touch.Holder != nil {
		thing.Holder = *touch.Holder
	}
	t.things[thing.ID], t.order = thing, append(t.order, thing.ID)
	update(t, h, brain.Touch{Keys: touch.Keys}, thing)
	return thing.ID
}

func update(t *held, h brain.Happening, touch brain.Touch, thing *brain.Thing) {
	for _, key := range touch.Keys {
		if _, found := t.keys[keyOf(key)]; !found {
			t.keys[keyOf(key)] = thing.ID
			thing.Keys = append(thing.Keys, key)
		}
		if key.Personal {
			thing.DataClass = brain.ClassPersonal
		}
	}
	if touch.State != "" {
		thing.State = touch.State
	}
	if touch.Holder != nil && *touch.Holder != thing.Holder {
		thing.Holder, thing.Since = *touch.Holder, h.At
	}
	thing.Updated = h.At
}

func clone(thing *brain.Thing) brain.Thing {
	copied := *thing
	copied.Keys, copied.Links = slices.Clone(thing.Keys), slices.Clone(thing.Links)
	return copied
}

// Thing gives one thing.
func (p *Picture) Thing(_ context.Context, tenant, id string) (brain.Thing, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	thing, found := p.of(tenant).things[id]
	if !found {
		return brain.Thing{}, false, nil
	}
	return clone(thing), true, nil
}

// offsetOf reads a cursor the picture gave: a position, zero for none.
func offsetOf(cursor string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	parsed, err := strconv.Atoi(cursor)
	if err != nil {
		return 0, fmt.Errorf("the cursor %q is not one the picture gave", cursor)
	}
	return parsed, nil
}

func matches(q brain.Query, thing *brain.Thing) bool {
	return (q.Group == "" || thing.Group == q.Group) && (q.Kind == "" || thing.Kind == q.Kind) &&
		(q.State == "" || thing.State == q.State)
}

// Things gives one page of the things a query matches, in the order they were made.
func (p *Picture) Things(_ context.Context, tenant string, q brain.Query) ([]brain.Thing, string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.of(tenant)
	from, err := offsetOf(q.Cursor)
	if err != nil {
		return nil, "", err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = brain.IntakePage
	}
	page := []brain.Thing{}
	for at := from; at < len(t.order); at++ {
		thing := t.things[t.order[at]]
		if !matches(q, thing) {
			continue
		}
		if len(page) == limit {
			return page, strconv.Itoa(at), nil
		}
		page = append(page, clone(thing))
	}
	return page, "", nil
}

// Stuck gives every held thing waiting at least its kind's stuck age.
func (p *Picture) Stuck(_ context.Context, tenant string, now time.Time) ([]brain.Stuck, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stuck(p.of(tenant), now), nil
}

func (p *Picture) stuck(t *held, now time.Time) []brain.Stuck {
	stuck := []brain.Stuck{}
	for _, id := range t.order {
		thing := t.things[id]
		waited := now.Sub(thing.Since)
		if thing.Holder.Kind != brain.HolderNobody && waited >= p.settings.StuckAfter(thing.Kind) {
			stuck = append(stuck, brain.Stuck{Thing: clone(thing), Days: int(waited / (24 * time.Hour))})
		}
	}
	return stuck
}
