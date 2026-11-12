// Package knowledgestep runs a search line for the engine. The worker only maps what .for reads; the guard reads
// folder sources in, searches by words, fills the budget and marks every passage untrusted.
package knowledgestep

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrStore marks a knowledge store that did not answer. The step fails; it is never an empty result.
var ErrStore = errors.New("the knowledge store did not answer")

// ErrNoStore marks a guard that has no knowledge store to search.
var ErrNoStore = errors.New("this guard has no knowledge store")

// ErrQuestion marks a .for() that gave no question.
var ErrQuestion = errors.New("the search has no question")

// Store is the knowledge the guard searches: the driver and its name, and in fakes mode the filesystem its folder
// sources are read from, once a session for each set.
type Store struct {
	Driver  wire.Driver
	Name    string
	Folders fs.FS

	mu   sync.Mutex
	read map[string]bool
}

// Line is one search as the worker mapped it: the step and the question .for gave.
type Line struct {
	Step     *plan.Step
	Question any
}

// Outcome is what a search gives the run: the passages, always untrusted, and the knowledge.searched value.
type Outcome struct {
	Output []any
	Value  map[string]any
}

// ReadIn reads a set's folder sources into the driver now, so a document deleted from its folder is gone after it.
func (s *Store) ReadIn(ctx context.Context, set *plan.Step) (knowledge.Synced, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readIn(ctx, set)
}

func (s *Store) readIn(ctx context.Context, set *plan.Step) (knowledge.Synced, error) {
	if s.Folders == nil {
		return knowledge.Synced{}, nil
	}
	synced, err := knowledge.ReadFolders(ctx, s.Driver, s.Folders, set)
	if err != nil {
		return synced, fmt.Errorf("%w: %w", ErrStore, err)
	}
	if s.read == nil {
		s.read = map[string]bool{}
	}
	s.read[set.Set] = true
	return synced, nil
}

func (s *Store) readOnce(ctx context.Context, set *plan.Step) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.read[set.Set] {
		return nil
	}
	_, err := s.readIn(ctx, set)
	return err
}

// Run runs one search.
func Run(ctx context.Context, store *Store, line Line) (Outcome, error) {
	if store == nil || store.Driver == nil {
		return Outcome{}, fmt.Errorf("%w: %s cannot be searched; configure a knowledge driver or run in fakes mode",
			ErrNoStore, line.Step.Set)
	}
	question, ok := line.Question.(string)
	if !ok || strings.TrimSpace(question) == "" {
		return Outcome{}, fmt.Errorf("%w: the .for() of %s gave no text to search for", ErrQuestion, line.Step.Set)
	}
	if err := store.readOnce(ctx, line.Step); err != nil {
		return Outcome{}, err
	}
	passages, err := knowledge.Search(ctx, store.Driver, knowledge.Query{
		Set: line.Step.Set, Question: question, MaxKb: line.Step.MaxKb,
	})
	if err != nil {
		return Outcome{}, fmt.Errorf("%w: %w", ErrStore, err)
	}
	return Outcome{Output: outputOf(passages), Value: store.value(line.Step, passages)}, nil
}

func outputOf(passages []wire.Passage) []any {
	output := make([]any, 0, len(passages))
	for _, passage := range passages {
		data, _ := json.Marshal(passage)
		var each any
		_ = json.Unmarshal(data, &each)
		output = append(output, each)
	}
	return output
}

// value is what knowledge.searched carries: each passage by id and version, never its text or the question.
func (s *Store) value(step *plan.Step, passages []wire.Passage) map[string]any {
	refs := make([]any, 0, len(passages))
	for _, passage := range passages {
		ref := map[string]any{"id": passage.Address, "version": passage.Version, "dataClass": passage.DataClass}
		if passage.Source.Name != "" {
			ref["source"] = passage.Source.Name
		}
		if passage.Score != nil {
			ref["score"] = *passage.Score
		}
		refs = append(refs, ref)
	}
	budget := step.MaxKb
	if budget <= 0 {
		budget = knowledge.DefaultMaxKb
	}
	value := map[string]any{"set": step.Set, "passages": refs, "search": "words", "budgetKb": budget}
	if s.Name != "" {
		value["store"] = s.Name
	}
	return value
}
