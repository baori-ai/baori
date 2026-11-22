package learningtest_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
)

// @obligation AC-6
// TestLearningFakePassesConformance runs the one learning suite against the in-memory fakes.
func TestLearningFakePassesConformance(t *testing.T) {
	learningtest.Run(t, learningtest.Harness{
		Lessons:  func(*testing.T) learning.LessonStore { return learningtest.NewLessons() },
		Cases:    func(*testing.T) learning.CaseStore { return learningtest.NewCases() },
		Switches: func(*testing.T) learning.Switches { return learningtest.NewSwitches() },
		Tickets:  func(*testing.T) learning.TicketSender { return learningtest.NewTickets("jira") },
	})
	learningtest.Run(t, learningtest.Harness{})
}

// @obligation AC-6
// TestTheFakeEntitlementGivesItsGrant holds the fake licence to the grant it was given.
func TestTheFakeEntitlementGivesItsGrant(t *testing.T) {
	grant := learning.Grant{Allowed: false, Reason: learning.GrantNoGrant}
	if got := (learningtest.Entitlement{Grant: grant}).Momo(context.Background(), time.Now()); got != grant {
		t.Errorf("the fake gave %+v", got)
	}
	sender := learningtest.NewTickets("jira")
	ticket, _ := sender.Create(context.Background(), learning.Brief{Lesson: "L-9"})
	again, _ := sender.Create(context.Background(), learning.Brief{Lesson: "L-9"})
	if ticket.Key != again.Key || ticket.State != learning.TicketCreated {
		t.Errorf("a second create gave %+v after %+v", again, ticket)
	}
}
