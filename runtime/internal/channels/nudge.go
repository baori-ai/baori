package channels

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The bound on the replies one person is shown for refused presses: at most replyBurst in replyWindow. Every press is
// still an event.
const (
	replyBurst  = 3
	replyWindow = time.Minute
)

// nudge posts a reminder or an escalation in the thread of the approval's open card, naming the time left. Each is
// posted once per card: a restart or a second note of the same nudge posts nothing.
func (s *Service) nudge(ch channel, note engine.ChannelNote) []engine.CardSent {
	kind := store.NudgeRemind
	if note.Kind == engine.NoteEscalated {
		kind = store.NudgeEscalate
	}
	sent := []engine.CardSent{}
	for _, card := range s.cardsOf(note.Approval.ID, ch.connection) {
		if card.State != store.CardOpen || slices.Contains(card.Nudged, kind) {
			continue
		}
		text := s.nudgeText(note)
		_, err := s.call(func(ctx context.Context) (string, error) { return "", ch.driver.Reply(ctx, card.Ref, text) })
		if err != nil {
			sent = append(sent, s.failed(ch, Compose(note, s.options.Console), err))
			continue
		}
		next := card
		next.Nudged = append(slices.Clone(card.Nudged), kind)
		s.save(next)
		sent = append(sent, engine.CardSent{Connection: ch.connection, To: ch.to, Card: note.Kind, Thread: card.Ref})
	}
	return sent
}

func (s *Service) nudgeText(note engine.ChannelNote) string {
	lead := "Reminder: this approval is still waiting."
	if note.Kind == engine.NoteEscalated {
		lead = "Escalated: this approval is still waiting, and more people were told."
	}
	if note.Approval.ExpiresAt.IsZero() {
		return lead + " Answer on the card above."
	}
	left := note.Approval.ExpiresAt.Sub(s.options.Clock.Now()).Round(time.Minute)
	return fmt.Sprintf("%s %s left to answer on the card above.", lead, max(left, 0))
}

// tell shows a person a reply only they can read, at most replyBurst in replyWindow each; a flood is still recorded,
// only not answered.
func (s *Service) tell(driver Driver, press Press, text string) {
	if !s.mayReply(press.User) {
		return
	}
	_, err := s.call(func(ctx context.Context) (string, error) {
		return "", driver.Ephemeral(ctx, press.Ref, press.User, text)
	})
	if err != nil {
		reason, _, _ := reasonOf(err)
		s.options.Logger.Warn("a reply to a press could not be sent", "approvalId", press.Approval, "reason", reason)
	}
}

func (s *Service) mayReply(user string) bool {
	now := s.options.Clock.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	recent := slices.DeleteFunc(slices.Clone(s.replies[user]), func(at time.Time) bool {
		return now.Sub(at) >= replyWindow
	})
	if len(recent) >= replyBurst {
		s.replies[user] = recent
		return false
	}
	s.replies[user] = append(recent, now)
	return true
}
