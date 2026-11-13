package knowledgestep

import (
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrNoReRead marks a re-read completed or asked for that was never planned.
var ErrNoReRead = errors.New("no re-read of this knowledge set is planned")

// ReRead is a planned re-read of a set after its embedding model changed, from the model its vectors were made with
// to the one it is pinned to now.
type ReRead struct {
	Set  string
	From string
	To   string
}

// Copy is the stored copy of a set a search reads: the set name it is kept under and the model of its vectors.
type Copy struct {
	Set   string
	Model string
}

// CopyName is the set name the new copy of a planned re-read is read into, beside the copy searches still read.
func CopyName(set, model string) string {
	return set + "@" + model
}

// PlanReRead records a re-read of a set: until it completes, every search answers from the old copy under the old
// model, so vectors of two models never mix in one search (6.11 guard check 12).
func (s *Store) PlanReRead(reRead ReRead) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.copies == nil {
		s.copies = map[string]Copy{}
	}
	s.copies[reRead.Set] = Copy{Set: reRead.Set, Model: reRead.From}
	if s.planned == nil {
		s.planned = map[string]ReRead{}
	}
	s.planned[reRead.Set] = reRead
}

// ReReadStep is the set step the new copy is read into: the same sources, under the copy's name and the new model.
func (s *Store) ReReadStep(set *plan.Step) (*plan.Step, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reRead, ok := s.planned[set.Set]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoReRead, set.Set)
	}
	step := *set
	step.Set, step.Embedding = CopyName(set.Set, reRead.To), reRead.To
	return &step, nil
}

// CompleteReRead switches a set to its new copy and model in one step, once the new copy is read in.
func (s *Store) CompleteReRead(set string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	reRead, ok := s.planned[set]
	if !ok {
		return fmt.Errorf("%w: %s", ErrNoReRead, set)
	}
	s.copies[set] = Copy{Set: CopyName(set, reRead.To), Model: reRead.To}
	delete(s.planned, set)
	return nil
}

// copyOf is the copy a search of a set reads while a re-read is planned or after it completed.
func (s *Store) copyOf(set string) (Copy, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, ok := s.copies[set]
	return held, ok
}
