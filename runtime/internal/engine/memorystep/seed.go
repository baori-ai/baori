package memorystep

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrSeed marks records a Memory.fake gave that are not fields by subject.
var ErrSeed = errors.New("the Memory.fake records cannot be read")

// Seeds tells whether a memory still waits for its Memory.fake records this session. A real store is never seeded.
func (s *Store) Seeds(name string) bool {
	if s == nil || s.Real {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.seeded[name]
}

// Seed writes the records a Memory.fake gave, as {records: {id: fields}}, into the session store once a session, for
// each subject that holds no record yet, so a second Play keeps what the first remembered. Seeds come from the test's
// author and are trusted.
func (s *Store) Seed(ctx context.Context, step *plan.Step, answer any, by memory.Writer) error {
	s.mu.Lock()
	if s.seeded == nil {
		s.seeded = map[string]bool{}
	}
	done := s.seeded[step.Memory]
	s.seeded[step.Memory] = true
	s.mu.Unlock()
	if done || s.Real {
		return nil
	}
	given, _ := answer.(map[string]any)
	records, _ := given["records"].(map[string]any)
	seeding := *step
	seeding.Verb, seeding.Increment, seeding.Append = plan.VerbRemember, nil, nil
	for _, id := range slices.Sorted(maps.Keys(records)) {
		fields, ok := records[id].(map[string]any)
		if !ok {
			return fmt.Errorf("%w: each subject of the Memory.fake of %s needs an object of fields", ErrSeed, step.Memory)
		}
		if err := s.seedOne(ctx, Line{Step: &seeding, Subject: id, With: fields, Writer: by}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) seedOne(ctx context.Context, given Line) error {
	ready, err := prepared(s, given)
	if err != nil {
		return err
	}
	if _, found, err := s.read(ctx, ready); err != nil || found {
		return err
	}
	ready.Op = "seed_" + ready.key.SubjectDigest
	_, err = s.remember(ctx, ready)
	return err
}
