package claims_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/claims"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// careless can neither create a run nor hold, save or forget anything.
type careless struct{ *memory.Store }

func (careless) CreateRun(store.Run) error                        { return errBroken }
func (careless) HoldAnswer(store.TicketAnswer, int) (bool, error) { return false, errBroken }
func (careless) SaveStep(string, string, store.StepResult) error  { return errBroken }
func (careless) ForgetHeld(string, int) (int, error)              { return 0, errBroken }

// lax holds every early answer, a repeat and one over the cap alike, and lists none.
type lax struct{ *memory.Store }

func (lax) HoldAnswer(store.TicketAnswer, int) (bool, error)   { return true, nil }
func (lax) TicketAnswers(string) ([]store.TicketAnswer, error) { return nil, nil }

func TestTheHeldAnswerChecksNameAStoreThatBreaksTheirRules(t *testing.T) {
	for name, made := range map[string]func() store.Store{
		"careless": func() store.Store { return careless{memory.New()} },
		"lax":      func() store.Store { return lax{memory.New()} },
	} {
		found := suite.Record(t, func(r suite.T) {
			claims.On(r, claims.Harness{Fresh: func(*testing.T) store.Store { return made() }})
		})
		for _, check := range []string{"AC-24", "AC-27", "AC-23"} {
			if !strings.Contains(strings.Join(found, "\n"), check) {
				t.Errorf("the %s store passed %s: %v", name, check, found)
			}
		}
	}
}
