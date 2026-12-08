package tickets_test

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

type controlledHost struct {
	host
	verdict seams.Verdict
	err     error
}

func (c *controlledHost) TicketVerdict() (seams.Verdict, error) { return c.verdict, c.err }

// AC-10 AC-15 AC-33.
func TestAC10AC15AC33ATicketIsRefusedUnderStopHeldUnderEmergencyStopAndAcceptedUnderPause(t *testing.T) {
	path := tickets.Path + tickets.Token(keys(t).Ticket, ref())
	for _, c := range []struct {
		name    string
		verdict seams.Verdict
		err     error
		status  int
		reply   string
		taken   int
	}{
		{"pause", seams.Verdict{Outcome: seams.OutcomeKeep}, nil, 202, `"accepted"`, 1},
		{"emergency stop", seams.Verdict{Outcome: seams.OutcomeHold}, nil, 202, `"held"`, 1},
		{"an unread state", seams.Verdict{}, errors.New("broken"), 202, `"held"`, 1},
		{"stop", seams.Verdict{Outcome: seams.OutcomeRefuse, Sentence: "Stop is in force"}, nil, 410, `"stopped"`, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := &controlledHost{host: host{first: true}, verdict: c.verdict, err: c.err}
			clock := now()
			handler := tickets.Handler(h, keys(t).Ticket, func() time.Time { return clock }, slog.New(slog.DiscardHandler))
			got := post(t, handler, http.MethodPost, path, "application/json", `{"verified":true}`)
			if got.Code != c.status || !strings.Contains(got.Body.String(), c.reply) || len(h.answers) != c.taken {
				t.Errorf("got %d %s with %d answers taken", got.Code, got.Body.String(), len(h.answers))
			}
			if strings.Contains(got.Body.String(), path[len(tickets.Path):]) {
				t.Error("the reply holds the token")
			}
		})
	}
	bad := post(t, tickets.Handler(&controlledHost{verdict: seams.Verdict{Outcome: seams.OutcomeRefuse}}, keys(t).Ticket,
		now, slog.New(slog.DiscardHandler)), http.MethodPost, path+"x", "application/json", `{}`)
	if bad.Code != http.StatusNotFound || strings.Contains(bad.Body.String(), "stopped") {
		t.Errorf("a bad token under stop gave %d %s", bad.Code, bad.Body.String())
	}
}
