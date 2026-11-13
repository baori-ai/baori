package knowledgestep

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrFake marks documents a Knowledge.fake gave that are not text by document id.
var ErrFake = errors.New("the Knowledge.fake documents cannot be read")

// FakesWanted tells whether a set still waits for its Knowledge.fake documents this session: in fakes mode, for a set
// with a connection source. A real store is never given them.
func (s *Store) FakesWanted(set *plan.Step) bool {
	if s == nil || s.Folders == nil || s.Driver == nil {
		return false
	}
	if _, ok := knowledge.ConnectionSource(set); !ok {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.faked[set.Set]
}

// ReadFakes reads the documents a Knowledge.fake gave, as {documents: {id: text}}, into the store once a session, in
// place of the set's connection source. A set with no fake has no such documents and searches only its folders.
func (s *Store) ReadFakes(ctx context.Context, set *plan.Step, answer any, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.faked[set.Set] {
		return nil
	}
	if s.faked == nil {
		s.faked = map[string]bool{}
	}
	s.faked[set.Set] = true
	given, _ := answer.(map[string]any)
	raw, _ := given["documents"].(map[string]any)
	documents := make(map[string]string, len(raw))
	for id, text := range raw {
		written, ok := text.(string)
		if !ok {
			return fmt.Errorf("%w: each document of the Knowledge.fake of %s needs its text", ErrFake, set.Set)
		}
		documents[id] = written
	}
	if _, err := knowledge.ReadFakes(ctx, s.Driver, set, documents, now); err != nil {
		return fmt.Errorf("%w: %w", ErrStore, err)
	}
	return nil
}
