// Package subjects shows everything the guard keeps about one subject and erases it (rule 13): the memory
// records about it, the stored content of the runs tagged with it and its knowledge documents. Erase then sets the
// do-not-remember marker, so the subject is not remembered again (rule 14). Only a caller with full access reaches
// either, and each one run writes an audit record that names the subject by its digest only.
package subjects

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/runfolder"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
)

// ErrNoKey marks a guard with no memory key, which cannot name a subject by its digest.
var ErrNoKey = errors.New("this guard has no memory key")

// ErrAsked marks a request that names no subject.
var ErrAsked = errors.New("the request names no subject")

// Service reaches every place a subject is kept.
type Service struct {
	Store     store.Store
	Memory    *memorystep.Store
	Knowledge *knowledgestep.Store
	// Folders erases the run folders; nil on a guard that keeps none.
	Folders Folders
	// Loops is the checkpoint book: erase forgets each erased run's loop checkpoints and item results. Nil keeps none.
	Loops checkpoints.Book
	Now   func() time.Time
	// Audit is the log every show and erase writes its audit record to. Nil writes to the default logger.
	Audit *slog.Logger
	// Parts are the other places a person's data lives (entry versions, kept cases, the picture), shown and erased
	// after the service's own records, then every part a module registered (Register).
	Parts []hooks.SubjectPart
}

// Asked names a subject by its kind and its id, as the application knows it.
type Asked struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	// Who is the caller who asked, set by the guard, kept with an erasure that waits for a live run to end.
	Who string `json:"-"`
}

// Folders erases what run folders hold of a person: runfolder's Indexer.
type Folders interface {
	Erase(ctx context.Context, runID string) (int, error)
	Hold(ctx context.Context, runID, who string, at time.Time) error
}

// Record is one memory record about the subject, its personal fields opened for the person who asked.
type Record struct {
	Memory  string         `json:"memory"`
	Fields  map[string]any `json:"fields"`
	Trust   map[string]any `json:"trust,omitempty"`
	Written time.Time      `json:"written"`
	Run     string         `json:"run,omitempty"`
	Agent   string         `json:"agent,omitempty"`
}

// Run is one run tagged with the subject.
type Run struct {
	ID      string    `json:"id"`
	Agent   string    `json:"agent"`
	Status  string    `json:"status"`
	Created time.Time `json:"created"`
}

// Shown is everything about a subject.
type Shown struct {
	Kind          string   `json:"kind"`
	Digest        string   `json:"digest"`
	Records       []Record `json:"records"`
	Runs          []Run    `json:"runs"`
	DoNotRemember bool     `json:"doNotRemember"`
	// Parts is what each other place a person's data lives holds about the subject, by the part's name.
	Parts map[string][]map[string]any `json:"parts,omitempty"`
}

// Erased is what an erase removed.
type Erased struct {
	Kind     string `json:"kind"`
	Digest   string `json:"digest"`
	Records  int    `json:"records"`
	Runs     int    `json:"runs"`
	Passages int    `json:"passages"`
	// Files is how many run folder files were removed; each INDEX.md was written again from its erased record.
	Files int `json:"files"`
	// Parts is how many rows each other place a person's data lives erased, by the part's name.
	Parts map[string]int `json:"parts,omitempty"`
	// Pending lists the live runs whose record and folder are erased when each ends.
	Pending []string `json:"pending,omitempty"`
	// Notes are the sentences about what the erase could not reach, such as records under older memory keys.
	Notes []string `json:"notes,omitempty"`
}

func (s *Service) subject(asked Asked) (wire.Subject, error) {
	if strings.TrimSpace(asked.Kind) == "" || strings.TrimSpace(asked.ID) == "" {
		return wire.Subject{}, fmt.Errorf("%w; give the subject's kind and id, such as customer c-42", ErrAsked)
	}
	if s.Memory == nil || len(s.Memory.Key) == 0 {
		return wire.Subject{}, fmt.Errorf("%w, so it cannot find a subject; set %s", ErrNoKey, memory.KeyEnv)
	}
	if err := s.Memory.Missing(); err != nil {
		return wire.Subject{}, err
	}
	digest, err := memory.DigestChecked(s.Memory.Key, asked.Kind, asked.ID)
	if err != nil {
		return wire.Subject{}, err
	}
	return wire.Subject{Tenant: memory.DefaultTenant, SubjectKind: asked.Kind, SubjectDigest: digest}, nil
}

func tagOf(subject wire.Subject) string {
	return subject.SubjectKind + ":" + subject.SubjectDigest
}

// Show gives everything the guard keeps about a subject.
func (s *Service) Show(ctx context.Context, asked Asked) (Shown, error) {
	subject, err := s.subject(asked)
	if err != nil {
		return Shown{}, err
	}
	shown := Shown{Kind: subject.SubjectKind, Digest: subject.SubjectDigest, Records: []Record{}, Runs: []Run{}}
	if shown.DoNotRemember, err = memory.Marked(ctx, s.Memory.Driver, subject); err != nil {
		return Shown{}, err
	}
	if shown.Records, err = s.records(ctx, subject); err != nil {
		return Shown{}, err
	}
	runs, err := s.Store.RunsAbout(tagOf(subject))
	if err != nil {
		return Shown{}, err
	}
	for _, run := range runs {
		shown.Runs = append(shown.Runs, Run{ID: run.ID, Agent: run.Agent, Status: run.Status, Created: run.Created})
	}
	shown.Parts, err = s.showParts(withRuns(withAsked(ctx, asked.ID), runIDs(runs)), subject)
	return shown, err
}

type (
	askedKey struct{}
	runsKey  struct{}
)

// runIDs are the ids of runs.
func runIDs(runs []store.Run) []string {
	ids := make([]string, 0, len(runs))
	for _, run := range runs {
		ids = append(ids, run.ID)
	}
	return ids
}

func withRuns(ctx context.Context, ids []string) context.Context {
	return context.WithValue(ctx, runsKey{}, ids)
}

// SubjectRuns gives the ids of the runs tagged with the subject a part is shown or erased for, so a part whose
// records name a run, such as the run logs and the shadow answers, finds the subject's records by them.
func SubjectRuns(ctx context.Context) []string {
	ids, _ := ctx.Value(runsKey{}).([]string)
	return ids
}

func withAsked(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, askedKey{}, id)
}

// AskedID gives the id of the subject a part is shown or erased for, as a part whose rows are keyed by its own digest
// of the id needs it beside the memory digest (the Brain picture keys personal values per tenant).
func AskedID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(askedKey{}).(string)
	return id, ok && id != ""
}

// showParts gives what each part holds about the subject, after the service's own records.
func (s *Service) showParts(ctx context.Context, subject wire.Subject) (map[string][]map[string]any, error) {
	parts := s.parts()
	if len(parts) == 0 {
		return nil, nil
	}
	shown := map[string][]map[string]any{}
	for _, part := range parts {
		rows, err := part.Show(ctx, subject.Tenant, subject.SubjectKind, subject.SubjectDigest)
		if err != nil {
			return nil, fmt.Errorf("the %s could not show the subject: %w", part.Name(), err)
		}
		shown[part.Name()] = rows
	}
	return shown, nil
}

// eraseParts erases the subject from each part, after the service's own records.
func (s *Service) eraseParts(ctx context.Context, subject wire.Subject, erased *Erased) error {
	for _, part := range s.parts() {
		removed, err := part.Erase(ctx, subject.Tenant, subject.SubjectKind, subject.SubjectDigest)
		if err != nil {
			return fmt.Errorf("the %s could not erase the subject: %w", part.Name(), err)
		}
		if erased.Parts == nil {
			erased.Parts = map[string]int{}
		}
		erased.Parts[part.Name()] = removed
		erased.Notes = appendNote(erased.Notes, part)
	}
	return nil
}

// records gives the subject's memory records as subject:show shows them: a waiting entry of the learning hooks is
// left out by the hooks' one readability predicate, and erase removes it all the same.
func (s *Service) records(ctx context.Context, subject wire.Subject) ([]Record, error) {
	found, err := s.kept(ctx, subject)
	if err != nil {
		return nil, err
	}
	records := []Record{}
	for _, record := range found {
		if hooks.Readable(record.learning) {
			records = append(records, record.Record)
		}
	}
	return records, nil
}

// keptRecord is one memory record about the subject with its learning block.
type keptRecord struct {
	Record
	learning *wire.Learning
}

// kept gives every memory record about the subject, waiting ones included, its personal fields opened.
func (s *Service) kept(ctx context.Context, subject wire.Subject) ([]keptRecord, error) {
	found, err := s.Memory.Driver.ListSubject(ctx, subject)
	if err != nil {
		return nil, fmt.Errorf("the memory store could not list the subject: %w", err)
	}
	records := []keptRecord{}
	for _, record := range found {
		if record.Key.Memory == memory.MarkerMemory {
			continue
		}
		body := record.Body
		if len(body.Envelope.Sealed) > 0 && s.Memory.Sealer != nil {
			if body, err = s.Memory.Sealer.Open(body, record.Key); err != nil {
				return nil, err
			}
		}
		trust := map[string]any{}
		for name, label := range body.Envelope.Trust {
			trust[name] = label
		}
		records = append(records, keptRecord{Record: Record{
			Memory: record.Key.Memory, Fields: body.Fields, Trust: trust, Written: body.Envelope.Written,
			Run: body.Envelope.Run, Agent: body.Envelope.Agent,
		}, learning: body.Envelope.Learning})
	}
	return records, nil
}

// Erase removes the subject's memory records, the stored content of every run tagged with it and its knowledge
// documents, then sets the do-not-remember marker.
func (s *Service) Erase(ctx context.Context, asked Asked) (Erased, error) {
	subject, err := s.subject(asked)
	if err != nil {
		return Erased{}, err
	}
	erased := Erased{Kind: subject.SubjectKind, Digest: subject.SubjectDigest}
	if erased.Records, err = s.eraseRecords(ctx, subject); err != nil {
		return Erased{}, err
	}
	runs, err := s.Store.RunsAbout(tagOf(subject))
	if err != nil {
		return Erased{}, err
	}
	for _, run := range runs {
		if err := s.eraseRun(ctx, run, asked.Who, &erased); err != nil {
			return Erased{}, err
		}
	}
	erased.Runs = len(runs) - len(erased.Pending)
	if erased.Passages, err = s.eraseDocuments(ctx, subject); err != nil {
		return Erased{}, err
	}
	if err := s.eraseParts(withRuns(withAsked(ctx, asked.ID), runIDs(runs)), subject, &erased); err != nil {
		return Erased{}, err
	}
	return erased, memory.Mark(ctx, s.Memory.Driver, subject, s.now())
}

// eraseRecords removes every memory record about the subject, waiting ones included, once each can be opened, and
// says how many it removed, the do-not-remember marker of an earlier erase not counted.
func (s *Service) eraseRecords(ctx context.Context, subject wire.Subject) (int, error) {
	if _, err := s.kept(ctx, subject); err != nil {
		return 0, err
	}
	marked, err := memory.Marked(ctx, s.Memory.Driver, subject)
	if err != nil {
		return 0, err
	}
	removed, err := s.Memory.Driver.DeleteSubject(ctx, subject)
	if err != nil {
		return 0, fmt.Errorf("the memory store could not erase the subject: %w", err)
	}
	if marked {
		removed--
	}
	return removed, nil
}

// eraseDocuments removes the subject's knowledge documents and says how many passages went with them.
func (s *Service) eraseDocuments(ctx context.Context, subject wire.Subject) (int, error) {
	if s.Knowledge == nil || s.Knowledge.Driver == nil {
		return 0, nil
	}
	removed, err := s.Knowledge.Driver.DeleteSubject(ctx, subject.Tenant, subject.SubjectKind, subject.SubjectDigest)
	if err != nil {
		return 0, fmt.Errorf("the knowledge store could not erase the subject: %w", err)
	}
	return removed, nil
}

// eraseRun erases a run's record, with its front desk items, and its folder; a live run is held until it ends.
func (s *Service) eraseRun(ctx context.Context, run store.Run, who string, erased *Erased) error {
	if s.Folders != nil && runfolder.Live(run.Status) {
		erased.Pending = append(erased.Pending, run.ID)
		return s.Folders.Hold(ctx, run.ID, who, s.now())
	}
	if err := s.Store.EraseContent(run.ID); err != nil {
		return err
	}
	if s.Loops != nil {
		if err := s.Loops.Forget(ctx, run.ID); err != nil {
			return fmt.Errorf("the loop checkpoints of %s could not be erased: %w", run.ID, err)
		}
	}
	if s.Folders == nil {
		return nil
	}
	removed, err := s.Folders.Erase(ctx, run.ID)
	erased.Files += removed
	if err != nil {
		return fmt.Errorf("the run folder of %s could not be erased: %w", run.ID, err)
	}
	return nil
}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}
