package lessons_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/lessons"
)

const (
	tenant       = "acme"
	refund       = "refund"
	roleApprover = "approver"
)

func monday() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC) }

func good() learning.Lesson {
	return learning.Lesson{
		Agent: refund, AgentVersion: "1.0.0", Kind: learning.KindKnowledge, Path: learning.PathData,
		Text: "Digital goods are refunded within 14 days.", Target: "policies", Expects: learning.MeasureWorks,
		Evidence: learning.Evidence{
			Reason: "approver-changed", Rationale: "approvers changed the answer",
			Runs: []string{"run_1", "run_2"}, Roles: []learning.RoleCount{{Role: roleApprover, People: 2}},
			Data: map[string]float64{"count": 4},
		},
	}
}

func proposer(store learning.LessonStore, names lessons.NameSource) *lessons.Proposer {
	return &lessons.Proposer{Store: store, Names: names, Clock: monday}
}

type fixedNames []string

func (f fixedNames) Names(context.Context, string, []string) ([]string, error) { return f, nil }

type brokenNames struct{}

func (brokenNames) Names(context.Context, string, []string) ([]string, error) {
	return nil, errors.New("the runs cannot be read")
}

// @obligation AC-60
// TestAGoodLessonIsKeptAsProposedWithItsEvidence keeps a lesson with its id, fingerprint, confidence and times.
func TestAGoodLessonIsKeptAsProposedWithItsEvidence(t *testing.T) {
	store, told := learningtest.NewLessons(), 0
	p := proposer(store, fixedNames{"Somebody Else"})
	p.Proposed = func(_ context.Context, _ string, l learning.Lesson) (learning.Lesson, error) {
		told++
		return l, nil
	}
	made, err := p.Propose(context.Background(), tenant, good())
	if err != nil || made.State != learning.StateProposed || made.Fingerprint == "" || made.Confidence <= 0 ||
		!made.Created.Equal(monday()) || told != 1 {
		t.Fatalf("the lesson was %+v, %v", made, err)
	}
	if kept, _, _ := store.Lesson(context.Background(), tenant, made.ID); kept.Evidence.Reason != "approver-changed" {
		t.Errorf("the lesson kept was %+v", kept)
	}
}

type refusal struct {
	name   string
	mutate func(*learning.Lesson)
	want   error
}

func says(text string) func(*learning.Lesson) {
	return func(l *learning.Lesson) { l.Text = text }
}

func refusals() []refusal {
	names, widens := learning.ErrNamesAPerson, learning.ErrWidens
	return []refusal{
		{"a name", says("Ask Zebulon Canary first."), names},
		{"a name in the rationale", func(l *learning.Lesson) { l.Evidence.Rationale = "zebulon canary said so" }, names},
		{"an email", says("Write to ann@example.com."), names},
		{"a digest", says("Subject hmac-sha256:ab12cd34 is slow."), names},
		{"a long hex", func(l *learning.Lesson) { l.Target = strings.Repeat("a1", 20) }, names},
		{"one person", func(l *learning.Lesson) { l.Evidence.Roles[0].People = 1 }, names},
		{"a count of one", says("Only one person approves these."), names},
		{"a ranking", says("The slowest approver holds these up."), names},
		{"a permission", says("Add write access to the refunds tool."), widens},
		{"a budget", says("Raise the budget so runs do not stop."), widens},
		{"a share above the cap", says("Set the budget share to 25%."), widens},
		{"a share as a fraction", says("Budget share of 0.5 is better."), widens},
		{"a lower threshold", says("Lower the approval threshold to 50."), widens},
		{"no approval", says("Skip the check and stop asking for approval."), widens},
		{"a guarded target", func(l *learning.Lesson) { l.Target = "Budget" }, widens},
	}
}

// @obligation AC-60
// TestNeverANameNeverWiden refuses, before a lesson exists, a lesson that holds a name, an email, a keyed digest or the
// count of one person, and one that adds a permission, raises the budget share above 10 percent or lowers a threshold
// (acceptance test 29).
func TestNeverANameNeverWiden(t *testing.T) {
	for _, c := range refusals() {
		store := learningtest.NewLessons()
		l := good()
		c.mutate(&l)
		_, err := proposer(store, fixedNames{"Zebulon Canary"}).Propose(context.Background(), tenant, l)
		if !errors.Is(err, c.want) {
			t.Errorf("%s gave %v, want %v", c.name, err, c.want)
		}
		if open, _ := store.Open(context.Background(), tenant, refund); len(open) != 0 {
			t.Errorf("%s left a lesson behind", c.name)
		}
	}
}

// @obligation AC-60
// TestWhatIsFineIsNotRefused keeps lessons that only sound close to a refusal, and stops when the names cannot be read.
func TestWhatIsFineIsNotRefused(t *testing.T) {
	for _, fine := range []string{
		"Budget share of 10% stays as it is.", "Reduce the budget spent on retries.",
		"Digital goods go 14 days.",
	} {
		l := good()
		l.Text = fine
		if _, err := proposer(learningtest.NewLessons(), nil).Propose(context.Background(), tenant, l); err != nil {
			t.Errorf("%q was refused: %v", fine, err)
		}
	}
	broken := proposer(learningtest.NewLessons(), brokenNames{})
	if _, err := broken.Propose(context.Background(), tenant, good()); err == nil {
		t.Error("a lesson was proposed though the names could not be read")
	}
}

// @obligation AC-62
// TestARefusedLessonIsNotProposedAgain remembers a refusal by the evidence fingerprint and refuses the same lesson
// even when written with other spacing, capitals and other runs behind it (M-7).
func TestARefusedLessonIsNotProposedAgain(t *testing.T) {
	store, ctx := learningtest.NewLessons(), context.Background()
	first, err := proposer(store, nil).Propose(ctx, tenant, good())
	if err != nil {
		t.Fatal(err)
	}
	if moved, _ := store.SetState(ctx, tenant, first.ID, learning.StateProposed, learning.StateRefused); !moved {
		t.Fatal("the lesson did not move to refused")
	}
	refusal := learning.Refusal{Lesson: first.ID, Agent: refund, Fingerprint: first.Fingerprint, At: monday()}
	if err := store.Refuse(ctx, tenant, refusal); err != nil {
		t.Fatal(err)
	}
	again := good()
	again.Text = "  DIGITAL goods are   refunded within 14 DAYS. "
	again.Evidence.Runs = []string{"run_9"}
	again.Evidence.Data = map[string]float64{"count": 40}
	if _, err := proposer(store, nil).Propose(ctx, tenant, again); !errors.Is(err, learning.ErrRefusedBefore) {
		t.Errorf("the refused lesson came back as %v", err)
	}
	other := good()
	other.Agent = "support"
	if _, err := proposer(store, nil).Propose(ctx, tenant, other); err != nil {
		t.Errorf("another agent's lesson was refused: %v", err)
	}
}

// @obligation AC-63
// TestNoSecondProposalForAnOpenLesson opens no second proposal while the first is open, and one again once it is
// final, held by the store's one open proposal per fingerprint.
func TestNoSecondProposalForAnOpenLesson(t *testing.T) {
	store, ctx := learningtest.NewLessons(), context.Background()
	first, err := proposer(store, nil).Propose(ctx, tenant, good())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := proposer(store, nil).Propose(ctx, tenant, good()); !errors.Is(err, learning.ErrOpenProposal) {
		t.Errorf("a second proposal gave %v", err)
	}
	if open, _ := store.Open(ctx, tenant, refund); len(open) != 1 {
		t.Errorf("%d proposals are open", len(open))
	}
	if moved, _ := store.SetState(ctx, tenant, first.ID, learning.StateProposed, learning.StateApplied); !moved {
		t.Fatal("the lesson did not move")
	}
	if _, err := proposer(store, nil).Propose(ctx, tenant, good()); err != nil {
		t.Errorf("a lesson after the first was final gave %v", err)
	}
}

// @obligation AC-60
// TestAnIdMatchesTheContractAndSortsByTime checks the id pattern of the contract and a default id from the clock.
func TestAnIdMatchesTheContractAndSortsByTime(t *testing.T) {
	pattern := regexp.MustCompile(`^L-[0-9A-HJKMNP-TV-Z]{26}$`)
	first, second := lessons.NewID(monday()), lessons.NewID(monday().Add(time.Hour))
	if !pattern.MatchString(first) || !pattern.MatchString(second) || first == second || first[:12] >= second[:12] {
		t.Errorf("ids %s and %s do not match the contract or do not sort by time", first, second)
	}
	p := &lessons.Proposer{Store: learningtest.NewLessons(), Clock: monday}
	made, err := p.Propose(context.Background(), tenant, good())
	if err != nil || !pattern.MatchString(made.ID) {
		t.Errorf("a default id was %q, %v", made.ID, err)
	}
}

// @obligation AC-60
// TestConfidenceGrowsWithEvidenceAndAgents checks the confidence worked out in code.
func TestConfidenceGrowsWithEvidenceAndAgents(t *testing.T) {
	if lessons.Confidence(0, 1) != 0 || lessons.Confidence(5, 1) != 0.5 || lessons.Confidence(500, 1) != 0.95 {
		t.Error("the confidence of one agent is wrong")
	}
	if lessons.Confidence(5, 3) <= lessons.Confidence(5, 1) || lessons.Words("A  b\tC") != "a b c" {
		t.Error("confidence does not grow with agents, or words are wrong")
	}
}
