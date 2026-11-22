package homes

import (
	"context"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/knowledge/home"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// HomesPart is the name subject:show and subject:erase give the learned documents kept on knowledge homes.
const HomesPart = "knowledge homes"

// Part is the learned documents of every homed set as one more place a person's data lives. A home folder is the
// set's on the connection, not a tenant's, so the tenant does not narrow it.
type Part struct {
	homes map[string]home.Searcher
}

var _ hooks.SubjectPart = Part{}

// PartOf gives the subject part of a driver Wrap gave, and false for a driver with no homed set.
func PartOf(d kwire.Driver) (Part, bool) {
	var routed driver
	switch got := d.(type) {
	case driver:
		routed = got
	case reReading:
		routed = got.driver
	default:
		return Part{}, false
	}
	return Part{homes: routed.homes}, true
}

// Name names the part.
func (Part) Name() string { return HomesPart }

// Show lists the set, the connection and the name of each homed document about the subject, never its text.
func (p Part) Show(ctx context.Context, _, kind, digest string) ([]map[string]any, error) {
	var shown []map[string]any
	for _, set := range p.sets() {
		docs, err := p.homes[set].Home.Subject(ctx, set, kind, digest)
		if err != nil {
			return nil, err
		}
		for _, doc := range docs {
			shown = append(shown, map[string]any{"set": set, "document": doc.Name})
		}
	}
	return shown, nil
}

// Erase empties every homed document about the subject and says how many it emptied.
func (p Part) Erase(ctx context.Context, _, kind, digest string) (int, error) {
	total := 0
	for _, set := range p.sets() {
		n, err := p.homes[set].Home.EraseSubject(ctx, set, kind, digest)
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func (p Part) sets() []string {
	sets := make([]string, 0, len(p.homes))
	for set := range p.homes {
		sets = append(sets, set)
	}
	slices.Sort(sets)
	return sets
}
