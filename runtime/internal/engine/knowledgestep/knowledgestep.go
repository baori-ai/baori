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

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/atsource"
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
	Key     []byte
	Meaning *Meaning
	Shaping *Shaping
	// AtSource asks a set at its sources, for a set with search source: the guard's searcher over the live
	// connection sources. Nil on a guard that reaches none.
	AtSource AtSource

	mu      sync.Mutex
	read    map[string]bool
	faked   map[string]bool
	copies  map[string]Copy
	planned map[string]ReRead
}

// AtSource asks a set's sources with their own search and reads only what matched (B12).
type AtSource interface {
	Search(ctx context.Context, set *plan.Step, question string) (atsource.Asked, error)
}

// Line is one search as the worker mapped it: the step, the question .for gave, and the subject .about gave with
// what it read and whether that was untrusted.
type Line struct {
	Step             *plan.Step
	Question         any
	Subject          any
	SubjectUntrusted bool
	SubjectReads     []string
	Meter            Meter
}

// Outcome is what a search gives the run: the passages, or the shaped result made from them, always untrusted, the
// knowledge.searched value, the knowledge.synced value when the set was read in for this search, and with a shaped
// result the passages it was made from, for the run record.
type Outcome struct {
	Output []any
	Value  map[string]any
	Synced map[string]any
	Chosen []any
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

// readOnce reads a set in the first time it is searched in the session, and gives the knowledge.synced value then.
func (s *Store) readOnce(ctx context.Context, set *plan.Step) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.read[set.Set] || s.Folders == nil {
		return nil, nil
	}
	synced, err := s.readIn(ctx, set)
	if err != nil {
		return nil, err
	}
	value := map[string]any{
		"set": set.Set, "documents": synced.Documents, keyPassages: synced.Passages, "removed": synced.Removed,
		"unstructured": synced.Unstructured,
	}
	if synced.PossiblyPersonal > 0 {
		value["possiblyPersonal"] = synced.PossiblyPersonal
	}
	if notRead := notReadIn(ctx, s.Folders, set); notRead > 0 {
		value["notRead"] = notRead
	}
	return value, nil
}

// Run runs one search.
func Run(ctx context.Context, store *Store, line Line) (Outcome, error) {
	if line.Step.Search == plan.SearchSource {
		return runAtSource(ctx, store, line)
	}
	question, err := searchable(store, line)
	if err != nil {
		return Outcome{}, err
	}
	step, held, err := store.stepOf(ctx, line.Step)
	if err != nil {
		return Outcome{}, err
	}
	query := knowledge.Query{Set: held.Set, Question: question, MaxKb: line.Step.MaxKb}
	if err := store.about(line, &query); err != nil {
		return Outcome{}, err
	}
	synced, err := store.readOnce(ctx, line.Step)
	if err != nil {
		return Outcome{}, err
	}
	vector, cost := store.vectorOf(ctx, step, question, line.Meter)
	query.Vector, query.Model = vector, step.Embedding
	passages, err := knowledge.Search(ctx, store.Driver, query)
	if err != nil {
		return Outcome{}, fmt.Errorf("%w: %w", ErrStore, err)
	}
	value := store.value(line.Step, passages)
	described(value, vector != nil, cost, query)
	if held.Model != "" {
		value["embedding"] = held.Model
	}
	outcome := Outcome{Output: outputOf(passages), Value: value, Synced: synced}
	return store.shaped(ctx, line, question, passages, outcome), nil
}

// searchable is the text a search looks for, refused when there is no knowledge driver to search or no text.
func searchable(store *Store, line Line) (string, error) {
	if store == nil || store.Driver == nil {
		return "", fmt.Errorf("%w: %s cannot be searched; configure a knowledge driver or run in fakes mode",
			ErrNoStore, line.Step.Set)
	}
	question, ok := line.Question.(string)
	if !ok || strings.TrimSpace(question) == "" {
		return "", fmt.Errorf("%w: the .for() of %s gave no text to search for", ErrQuestion, line.Step.Set)
	}
	return question, nil
}

// shaped gives the outcome a model shaped from the chosen passages when the set switches shaping on, with the chosen
// passages kept for the run record; otherwise the outcome stays the passages.
func (s *Store) shaped(
	ctx context.Context, line Line, question string, passages []wire.Passage, outcome Outcome,
) Outcome {
	shaped := s.shape(ctx, line.Step, question, passages, line.Meter)
	shapedValue(outcome.Value, shaped)
	if shaped != nil && shaped.Shaped {
		outcome.Chosen, outcome.Output = outcome.Output, outputOf([]Shaped{*shaped})
	}
	return outcome
}

// stepOf is the set as a search reads it: with a planned or completed re-read, the copy searches read and the model
// of its vectors; otherwise the set itself, refused when its pinned model is not the one its vectors were made with.
func (s *Store) stepOf(ctx context.Context, set *plan.Step) (*plan.Step, Copy, error) {
	if held, ok := s.copyOf(set.Set); ok {
		step := *set
		step.Embedding = held.Model
		return &step, held, nil
	}
	step, planned, err := s.plannedReRead(ctx, set)
	if err != nil || planned {
		return step, Copy{Set: set.Set, Model: modelOf(step)}, err
	}
	declared, err := s.declared(ctx, set)
	if err != nil {
		return nil, Copy{}, err
	}
	if err := checkEmbedding(set, declared); err != nil {
		return nil, Copy{}, err
	}
	return set, Copy{Set: set.Set}, nil
}

// described adds how a search ran to its knowledge.searched value: by meaning, its cost, and the subject's kind and
// digest when it was about one.
func described(value map[string]any, byMeaning bool, cost *events.Cost, query knowledge.Query) {
	if byMeaning {
		value["search"] = "meaning"
	}
	if cost != nil {
		value["cost"] = cost
	}
	if query.SubjectKind != "" {
		value["subjectKind"], value["subjectDigest"] = query.SubjectKind, query.SubjectDigest
	}
}

func outputOf[T any](passages []T) []any {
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
	value := map[string]any{"set": step.Set, keyPassages: refs, "search": "words", "budgetKb": budgetOf(step)}
	if s.Name != "" {
		value["store"] = s.Name
	}
	return value
}

// runAtSource asks a set at its sources: each source's search, then only the documents it matched, cut, ranked and
// filled into the budget, every passage untrusted. The knowledge index is not read.
func runAtSource(ctx context.Context, store *Store, line Line) (Outcome, error) {
	question, ok := line.Question.(string)
	if !ok || strings.TrimSpace(question) == "" {
		return Outcome{}, fmt.Errorf("%w: the .for() of %s gave no text to search for", ErrQuestion, line.Step.Set)
	}
	if store == nil || store.AtSource == nil {
		return Outcome{}, fmt.Errorf("%w: %s is asked at its sources, and this guard reaches no connection source; "+
			"run it on a live guard with its connections", ErrNoStore, line.Step.Set)
	}
	asked, err := store.AtSource.Search(ctx, line.Step, question)
	if err != nil {
		return Outcome{}, fmt.Errorf("%w: %w", ErrStore, err)
	}
	value := store.value(line.Step, asked.Passages)
	value["search"], value["read"] = plan.SearchSource, asked.Read
	outcome := Outcome{Output: outputOf(asked.Passages), Value: value}
	return store.shaped(ctx, line, question, asked.Passages, outcome), nil
}
