package inbox

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/hooks/hookstest"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	tenant           = "default"
	lessonID         = "L-01M804BX743JSRJZK9P7MTRT0E"
	ticketID         = "L-01M804BX743JSRJZK9P7MTRT0F"
	momoRun          = "run-momo"
	approvalID       = "ap-lesson"
	canary           = "CANARY-business-content-7731"
	agentRefund      = "refund"
	setFAQ           = "faq"
	runOne           = "run-1"
	roleFinance      = "finance"
	agentSupport     = "support"
	ownerOmar        = "omar"
	tenantAcme       = "acme"
	goodConfirmation = "good"
)

func now() time.Time { return time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC) }

func lessonOfPath(id string, path learning.Path) learning.Lesson {
	return learning.Lesson{
		ID: id, Agent: agentRefund, AgentVersion: "v3", Kind: learning.KindKnowledge, Path: path,
		Text: "Refunds need the receipt", Target: setFAQ,
		Evidence: learning.Evidence{
			Reason: "three hand-overs", Rationale: "people asked for the receipt each time",
			Runs: []string{runOne, "run-2"}, Roles: []learning.RoleCount{{Role: agentSupport, People: 3}},
			Data: map[string]float64{"handOvers": 3},
		},
		Expects: learning.MeasureWorks, Confidence: 0.8, Fingerprint: "fp-" + id, State: learning.StateWaiting,
		Approval: approvalID, Run: momoRun, Created: now(), Updated: now(),
	}
}

// people is the approvers file of the tests.
type people map[string][]string

func (p people) Person(name string) (approvers.Identity, bool, error) {
	roles, ok := p[name]
	return approvers.Identity{Name: name, Roles: roles}, ok, nil
}

func approversFile() people {
	return people{ownerOmar: {approvers.RoleOwner}, "ada": {approvers.RoleApprover}, "fin": {roleFinance}}
}

// counting is an Applier and a Settler that counts what reached it, failing while fail is set.
type counting struct {
	mu      sync.Mutex
	applied []string
	settled []string
	fail    error
}

func (c *counting) Apply(_ context.Context, _ string, l learning.Lesson, approver string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fail != nil {
		return c.fail
	}
	c.applied = append(c.applied, l.ID+":"+l.Text+":"+approver)
	return nil
}

func (c *counting) Settle(_ context.Context, _, lesson string, _ time.Time) (learning.State, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.settled = append(c.settled, lesson)
	return learning.StateApproved, nil
}

func (c *counting) counts() (int, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.applied), len(c.settled)
}

type world struct {
	store   *memory.Store
	answers *Answers
	lessons *learningtest.Lessons
	effects *counting
}

func newWorld(t *testing.T, l learning.Lesson) world {
	t.Helper()
	s := memory.New()
	run := store.Run{ID: momoRun, Agent: "momo", Status: "waiting", Actor: events.Actor{Kind: "schedule"}, Created: now()}
	if err := s.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateApproval(Proposal(l, approvalID, momoRun, "propose", now())); err != nil {
		t.Fatal(err)
	}
	lessons := learningtest.NewLessons()
	if err := lessons.Save(context.Background(), tenant, l); err != nil {
		t.Fatal(err)
	}
	effects := &counting{}
	answers := NewAnswers(Answers{
		Store: s, Lessons: lessons, People: approversFile(), Apply: effects, Settle: effects, Clock: now,
	})
	return world{store: s, answers: answers, lessons: lessons, effects: effects}
}

func approve(by string) store.Answer {
	return store.Answer{Slot: approvers.ApproveLessons, By: by, Decision: store.ApprovalApproved, Revision: 1, At: now()}
}

// layer is a hooks.Layer over the versions fake, enough for the learned list, undo and switch off.
type layer struct {
	hooks.Layer
	versions *hookstest.Versions
	refs     []hooks.EntryRef
	fail     error
}

func newLayer(t *testing.T, ref hooks.EntryRef, bodies ...string) *layer {
	t.Helper()
	l := &layer{versions: hookstest.NewVersions(), refs: []hooks.EntryRef{ref}}
	for i, body := range bodies {
		v := hooks.Version{
			Ref: ref, Version: i + 1, Body: json.RawMessage(body), At: now(),
			Provenance: hooks.Provenance{
				Origin: hooks.OriginLearned, State: hooks.StateApproved, Lesson: lessonID, ApprovedBy: ownerOmar,
				Evidence: []string{runOne},
			},
		}
		if err := l.versions.Record(context.Background(), v); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

func (l *layer) newest(ctx context.Context, ref hooks.EntryRef) ([]hooks.Version, error) {
	kept, err := l.versions.List(ctx, ref, hooks.KeepVersions)
	if err == nil && len(kept) == 0 {
		err = hooks.ErrNoEntry
	}
	return kept, err
}

func (l *layer) Learned(ctx context.Context, _, set, _ string, _ int) ([]hooks.Version, string, error) {
	if l.fail != nil {
		return nil, "", l.fail
	}
	rows := []hooks.Version{}
	for _, ref := range l.refs {
		kept, _ := l.newest(ctx, ref)
		if len(kept) > 0 && (set == "" || ref.Set == set) {
			rows = append(rows, kept[0])
		}
	}
	return rows, "next-page", nil
}

func (l *layer) write(
	ctx context.Context, ref hooks.EntryRef, by string, change func([]hooks.Version) (hooks.Version, error),
) (hooks.Version, error) {
	if l.fail != nil {
		return hooks.Version{}, l.fail
	}
	kept, err := l.newest(ctx, ref)
	if err != nil {
		return hooks.Version{}, err
	}
	next, err := change(kept)
	if err != nil {
		return hooks.Version{}, err
	}
	next.Ref, next.Version, next.At, next.Provenance.WrittenBy = ref, kept[0].Version+1, now(), by
	return next, l.versions.Record(ctx, next)
}

func (l *layer) Undo(ctx context.Context, ref hooks.EntryRef, by string) (hooks.Version, error) {
	return l.write(ctx, ref, by, func(kept []hooks.Version) (hooks.Version, error) {
		if len(kept) < 2 {
			return hooks.Version{}, hooks.ErrFirstVersion
		}
		previous := kept[1]
		previous.UndoOf = kept[0].Version
		return previous, nil
	})
}

func (l *layer) SwitchOff(ctx context.Context, ref hooks.EntryRef, by string) (hooks.Version, error) {
	return l.write(ctx, ref, by, func(kept []hooks.Version) (hooks.Version, error) {
		off := kept[0]
		off.Provenance.State = "off"
		return off, nil
	})
}

func bodyOf(t *testing.T, l *layer, ref hooks.EntryRef) string {
	t.Helper()
	kept, err := l.newest(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	return string(kept[0].Body)
}

func contains(list []string, want string) bool {
	return slices.Contains(list, want)
}
