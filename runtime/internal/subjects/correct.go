package subjects

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// NotMemory is the sentence of a correction that names a record other than a memory record about the subject.
const NotMemory = "only memory records about a subject can be corrected"

// ErrNotMemory marks a correction of a run, a document or any record that is not a memory record.
var ErrNotMemory = errors.New(NotMemory)

// ErrNoRecord marks a correction of a memory record the subject does not have, such as one of another subject.
var ErrNoRecord = errors.New("the subject has no such memory record")

// ErrNotText marks a correction of a memory field that holds no text, such as a count or a list.
var ErrNotText = errors.New("only the text of a memory record can be corrected")

// ErrChanged marks a correction of a record that was written again after the person read it.
var ErrChanged = errors.New("the record changed after you opened it, so nothing was corrected")

// changedError is ErrChanged with the text the record holds now.
type changedError struct{ current string }

func (e *changedError) Error() string { return ErrChanged.Error() }

func (e *changedError) Unwrap() error { return ErrChanged }

// recordName is how a correction names one text field of one memory record: <memory>.<field>.
var recordName = regexp.MustCompile(`^([a-z][a-z0-9-]*)\.([A-Za-z_][A-Za-z0-9_]*)$`)

// Correction names a subject, one text field of one memory record about it, as <memory>.<field>, and its new text.
type Correction struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Record string `json:"record"`
	Text   string `json:"text"`
	// Expected is the text the person saw when they wrote the new one. A record that holds another text by then is
	// refused with ErrChanged. Nil corrects whatever text is there, as the command does.
	Expected *string `json:"expected,omitempty"`
	// Who is the caller who asked, set by the guard; the corrected record is written by that person.
	Who string `json:"-"`
}

// Corrected names the record a correction changed.
type Corrected struct {
	Corrected string `json:"corrected"`
}

// Correct replaces the text of one field of one memory record about the subject and keeps no copy of the old text.
// The record keeps its key, so its subject never changes; the same correction twice gives the same answer and writes
// once.
func (s *Service) Correct(ctx context.Context, c Correction) (Corrected, error) {
	subject, err := s.subject(Asked{Kind: c.Kind, ID: c.ID})
	if err != nil {
		return Corrected{}, err
	}
	if strings.TrimSpace(c.Record) == "" || strings.TrimSpace(c.Text) == "" {
		return Corrected{}, fmt.Errorf("%w to correct; give the record as <memory>.<field>, such as "+
			"customer-notes.lastTopic, and its new text", ErrAsked)
	}
	named := recordName.FindStringSubmatch(c.Record)
	if named == nil {
		return Corrected{}, ErrNotMemory
	}
	key := memory.KeyOf(named[1], subject.SubjectKind, subject.SubjectDigest)
	found, held, err := s.Memory.Driver.Get(ctx, key)
	if err != nil {
		return Corrected{}, fmt.Errorf("the memory store could not read the record: %w", err)
	}
	if !held || !hooks.Readable(found.Body.Envelope.Learning) {
		return Corrected{}, noRecord(c.Record)
	}
	if err := s.replace(ctx, found, named[2], c); err != nil {
		return Corrected{}, err
	}
	return Corrected{Corrected: c.Record}, s.forgetVersions(ctx, found.Key)
}

func noRecord(record string) error {
	return fmt.Errorf("%w: %s is not a memory record about this subject; subject:show lists its records",
		ErrNoRecord, record)
}

// replace writes the record again with the field's new text, sealed again when it was sealed, only while the record
// is still the version it read.
func (s *Service) replace(ctx context.Context, found wire.Record, field string, c Correction) error {
	body, err := s.opened(found)
	if err != nil {
		return err
	}
	current, there := body.Fields[field]
	if !there {
		return noRecord(c.Record)
	}
	held, text := current.(string)
	if !text {
		return fmt.Errorf("%w; %s holds no text", ErrNotText, c.Record)
	}
	if c.Expected != nil && held != *c.Expected {
		return &changedError{current: held}
	}
	if current == c.Text {
		return nil
	}
	body.Fields = maps.Clone(body.Fields)
	body.Fields[field] = c.Text
	body.Envelope = s.correctedEnvelope(body.Envelope, field, c.Who)
	if body, err = s.resealed(body, found); err != nil {
		return err
	}
	put := wire.Put{Key: found.Key, Expected: found.Version, Expires: found.Expires, Body: body}
	result, err := s.Memory.Driver.PutIfVersion(ctx, put)
	if err != nil {
		return fmt.Errorf("the memory store could not correct the record: %w", err)
	}
	if result.Outcome != wire.OutcomeStored {
		return fmt.Errorf("%w; %s was written at the same moment, so send the correction again", ErrChanged, c.Record)
	}
	return nil
}

// sealing says whether a record holds sealed fields this guard can open and seal again.
func (s *Service) sealing(found wire.Record) bool {
	return len(found.Body.Envelope.Sealed) > 0 && s.Memory.Sealer != nil
}

// opened is a record's body with its sealed fields in clear.
func (s *Service) opened(found wire.Record) (wire.Body, error) {
	if !s.sealing(found) {
		return found.Body, nil
	}
	return s.Memory.Sealer.Open(found.Body, found.Key)
}

// resealed seals again the fields the record held sealed, the corrected one included.
func (s *Service) resealed(body wire.Body, found wire.Record) (wire.Body, error) {
	if !s.sealing(found) {
		return body, nil
	}
	personal := map[string]bool{}
	for _, name := range found.Body.Envelope.Sealed {
		personal[name] = true
	}
	return s.Memory.Sealer.Seal(body, found.Key, personal)
}
