package memorystep

import (
	"context"
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// The memory events, named as the stream names them.
const (
	eventRecalled   = "memory.recalled"
	eventRemembered = "memory.remembered"
	eventForgotten  = "memory.forgotten"
)

func (s *Store) remember(ctx context.Context, l line) (Outcome, error) {
	value := s.value(l, written(l))
	done := Outcome{Output: map[string]any{}, Event: eventRemembered, Value: value}
	marked, err := s.marked(ctx, l)
	if err != nil {
		return Outcome{}, err
	}
	if marked {
		value["marker"] = true
		return done, nil
	}
	if untrusted := slices.Clone(l.Untrusted); len(untrusted) > 0 {
		slices.Sort(untrusted)
		value["untrusted"] = untrusted
	}
	for range conflicts {
		finished, err := s.tryRemember(ctx, l, value)
		if err != nil || finished {
			return done, err
		}
	}
	return Outcome{}, fmt.Errorf("%w: %s kept changing under %d tries to remember", ErrStore, l.Step.Memory, conflicts)
}

// tryRemember reads, merges and puts once; false means another writer won the version and it is worth another try.
func (s *Store) tryRemember(ctx context.Context, l line, value map[string]any) (bool, error) {
	record, found, err := s.read(ctx, l)
	if err != nil {
		return false, err
	}
	if found {
		value["lastWritten"] = record.Body.Envelope.Written
	}
	write := memory.Write{
		Op: l.Op, Fields: l.With, Increment: l.Step.Increment, Append: l.Step.Append, Untrusted: l.Untrusted,
	}
	merged, applied, err := memory.Remember(record.Body, found, write, l.shape, l.Writer)
	if err != nil || !applied {
		return true, err
	}
	return s.store(ctx, l, record, merged)
}

func (s *Store) marked(ctx context.Context, l line) (bool, error) {
	if l.Step.SubjectKind == "" {
		return false, nil
	}
	marked, err := memory.Marked(ctx, s.Driver, wire.Subject{
		Tenant: l.key.Tenant, SubjectKind: l.key.SubjectKind, SubjectDigest: l.key.SubjectDigest,
	})
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrStore, err)
	}
	return marked, nil
}

// store seals the merged body and puts it if the version is still the one read; false means another writer won.
func (s *Store) store(ctx context.Context, l line, read wire.Record, merged wire.Body) (bool, error) {
	body := merged
	if len(l.shape.Personal) > 0 {
		if s.Sealer == nil {
			return false, fmt.Errorf("%w: %s has personal fields and the guard has no key to seal them",
				memory.ErrKey, l.Step.Memory)
		}
		sealed, err := s.Sealer.Seal(merged, l.key, l.shape.Personal)
		if err != nil {
			return false, err
		}
		body = sealed
	}
	result, err := s.Driver.PutIfVersion(ctx, wire.Put{
		Key: l.key, Expected: read.Version, Expires: memory.Expires(l.shape, l.Step.KeepDays, l.Writer.Now), Body: body,
	})
	if err != nil {
		return false, fmt.Errorf("%w: %s: %w", ErrStore, l.Step.Memory, err)
	}
	return result.Outcome == wire.OutcomeStored, nil
}

// written names the fields a remember touches: set, removed, counted or appended.
func written(l line) []string {
	names := slices.Concat(sortedNames(l.With), l.Step.Increment, l.Step.Append)
	slices.Sort(names)
	return slices.Compact(names)
}

// value is what every memory event carries: the memory, verb, subject kind and digest, fields, their classes, the
// store and how long it keeps a record. Never the subject id and never a field's value.
func (s *Store) value(l line, fields []string) map[string]any {
	value := map[string]any{"memory": l.Step.Memory, "verb": l.Step.Verb, "fields": fields}
	if l.Step.SubjectKind != "" {
		value["subjectKind"] = l.Step.SubjectKind
		value["subjectDigest"] = l.key.SubjectDigest
	}
	classes := map[string]any{}
	for _, name := range fields {
		if l.shape.Personal[name] {
			classes[name] = "personal"
		}
	}
	if len(classes) > 0 {
		value["dataClasses"] = classes
	}
	if s.Name != "" {
		value["store"] = s.Name
	}
	if days := memory.KeptFor(l.shape, l.Step.KeepDays); days > 0 {
		value["keepDays"] = days
	}
	if l.Step.Verb == plan.VerbRemember && !s.Real {
		value["wouldRemember"] = true
	}
	return value
}

// Shown is a memory line's output as an event may carry it: without its personal fields, which only the run holds.
func Shown(step *plan.Step, output any) any {
	fields, ok := output.(map[string]any)
	if !ok {
		return output
	}
	shape, err := memory.ShapeOf(shapeText(step))
	if err != nil || len(shape.Personal) == 0 {
		return output
	}
	shown := map[string]any{}
	for name, field := range fields {
		if !shape.Personal[name] {
			shown[name] = field
		}
	}
	return shown
}
