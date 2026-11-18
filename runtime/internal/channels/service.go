package channels

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The bounds of a post: how long one call may take and how often a transient failure is tried, each wait doubling
// from the first and never longer than the most, or what the channel's Retry-After names, up to the same most.
const (
	callTimeout = 10 * time.Second
	tries       = 4
	firstWait   = time.Second
	mostWait    = 30 * time.Second
)

// Options wires a service.
type Options struct {
	Store store.Store
	// Drivers holds the driver of each approval channel connection by connection name.
	Drivers map[string]Driver
	// Console is the address of the console, for the run page link.
	Console string
	Clock   engine.Clock
	Logger  *slog.Logger
	// Signings is how each connection's answers are verified: the scheme and the env key of the signing secret.
	Signings map[string]Signing
	// Env reads a signing secret by its env key. Nil reads nothing.
	Env func(string) string
	// FakeSecret signs and verifies every press on fakes, made fresh for each guard process; empty in live mode.
	FakeSecret string
}

// Signing is how a connection's answers are verified, by name only: the scheme and the env key of the secret, and for
// the teams scheme the published keys a token is checked against.
type Signing struct {
	Scheme string
	Secret string
	Keys   signing.TeamsKeys
}

// Service is the engine's Channels seam: it posts, updates and voids cards and posts nudges in their threads, through
// the customer's own app on each connection, and answers presses through the Answers desk.
type Service struct {
	options Options
	ctx     context.Context
	stop    context.CancelFunc
	owner   sync.WaitGroup
	mu      sync.Mutex
	replies map[string][]time.Time
	queued  map[string][]sending
}

// New returns a service over its drivers.
func New(options Options) *Service {
	ctx, stop := context.WithCancel(context.Background())
	return &Service{
		options: options, ctx: ctx, stop: stop, replies: map[string][]time.Time{}, queued: map[string][]sending{},
	}
}

// Wait blocks until every press taken so far is answered and every note sent so far is shown.
func (s *Service) Wait() {
	s.owner.Wait()
}

// Close stops every call and wait in flight, drops the notes not yet shown and waits for its work to stop.
func (s *Service) Close() {
	s.stop()
	s.owner.Wait()
}

// Holds says a connection is an approval channel here.
func (s *Service) Holds(connection string) bool {
	_, held := s.options.Drivers[connection]
	return held
}

// Connections lists the approval channel connections, sorted.
func (s *Service) Connections() []string {
	return slices.Sorted(maps.Keys(s.options.Drivers))
}

// Tell shows a note on every approval channel the approval's via names, and says what each card did. A failure never
// fails or answers the run: it is reported by its reason, and the console stays the answer path.
func (s *Service) Tell(note engine.ChannelNote) []engine.CardSent {
	sent := []engine.CardSent{}
	for _, connection := range slices.Sorted(maps.Keys(note.Via)) {
		driver, isChannel := s.options.Drivers[connection]
		if !isChannel {
			continue
		}
		to, _ := note.Via[connection].(string)
		sent = append(sent, s.tellOne(note, channel{connection: connection, to: to, driver: driver})...)
	}
	return sent
}

type channel struct {
	connection string
	to         string
	driver     Driver
}

func (s *Service) tellOne(note engine.ChannelNote, ch channel) []engine.CardSent {
	card := Compose(note, s.options.Console)
	switch note.Kind {
	case engine.NoteHandedOver:
		return []engine.CardSent{s.handOver(ch, card)}
	case engine.NoteRequested:
		return []engine.CardSent{s.post(ch, card)}
	case engine.NoteReopened:
		return s.repost(ch, card)
	case engine.NoteReminded, engine.NoteEscalated:
		return s.nudge(ch, note)
	default:
		return s.update(ch, card)
	}
}

// handOver posts a hand-over to one person, as a card with nothing to answer; no approval card is kept for it.
func (s *Service) handOver(ch channel, card Card) engine.CardSent {
	card.State = CardHandedOver
	ref, err := s.tryPost(ch, card)
	if err != nil {
		return s.failed(ch, card, err)
	}
	return engine.CardSent{Connection: ch.connection, To: ch.to, Card: CardHandedOver, Thread: ref}
}

func (s *Service) post(ch channel, card Card) engine.CardSent {
	ref, err := s.tryPost(ch, card)
	if err != nil {
		return s.failed(ch, card, err)
	}
	s.save(store.Card{
		ApprovalID: card.ApprovalID, Connection: ch.connection, Channel: ch.to, Ref: ref, Revision: card.Revision,
		State: store.CardOpen,
	})
	return engine.CardSent{Connection: ch.connection, To: ch.to, Card: "posted", Thread: ref}
}

// tryPost posts a card, trying a transient failure again after a wait that doubles, or that Retry-After names, and
// stopping at once on a permanent one.
func (s *Service) tryPost(ch channel, card Card) (string, error) {
	wait := firstWait
	var err error
	for try := 1; ; try++ {
		var ref string
		ref, err = s.call(func(ctx context.Context) (string, error) { return ch.driver.Post(ctx, ch.to, card) })
		_, permanent, after := reasonOf(err)
		if err == nil || permanent || try == tries {
			return ref, err
		}
		if after > 0 {
			wait = after
		}
		if s.options.Clock.Sleep(s.ctx, min(wait, mostWait)) != nil {
			return "", err
		}
		wait *= 2
	}
}

func (s *Service) call(do func(ctx context.Context) (string, error)) (string, error) {
	ctx, cancel := context.WithTimeout(s.ctx, callTimeout)
	defer cancel()
	return do(ctx)
}

func (s *Service) failed(ch channel, card Card, err error) engine.CardSent {
	reason, _, _ := reasonOf(err)
	s.options.Logger.Warn("an approval card could not be sent", slog.String("runId", card.RunID),
		slog.String("approvalId", card.ApprovalID), slog.String("connection", ch.connection),
		slog.String("reason", reason))
	return engine.CardSent{Connection: ch.connection, To: ch.to, Card: "failed", Reason: reason}
}

// repost posts the card of the new values after a material edit, then marks every open card before it replaced, with
// a link to the new one. The old card is kept, never deleted.
func (s *Service) repost(ch channel, card Card) []engine.CardSent {
	posted := s.post(ch, card)
	sent := []engine.CardSent{posted}
	for _, old := range s.cardsOf(card.ApprovalID, ch.connection) {
		if old.State != store.CardOpen || old.Revision == card.Revision {
			continue
		}
		voided := card
		voided.Revision = old.Revision
		voided = voided.Voided(posted.Thread)
		voided.State, voided.Answers, voided.Decision = store.CardVoided, nil, ""
		sent = append(sent, s.apply(ch, old, voided))
	}
	return sent
}

// update shows a new state on the open cards of the approval. A card only moves on: an answered or expired card never
// shows an older state again.
func (s *Service) update(ch channel, card Card) []engine.CardSent {
	sent := []engine.CardSent{}
	for _, old := range s.cardsOf(card.ApprovalID, ch.connection) {
		if old.State != store.CardOpen {
			continue
		}
		shown := card
		shown.Revision = old.Revision
		sent = append(sent, s.apply(ch, old, shown))
	}
	return sent
}

func (s *Service) apply(ch channel, old store.Card, card Card) engine.CardSent {
	_, err := s.call(func(ctx context.Context) (string, error) { return "", ch.driver.Update(ctx, old.Ref, card) })
	if err != nil {
		return s.failed(ch, card, err)
	}
	next := old
	next.State, next.ReplacedBy = card.State, card.ReplacedBy
	s.save(next)
	return engine.CardSent{Connection: ch.connection, To: ch.to, Card: cardWord(card), Thread: old.Ref}
}

func cardWord(card Card) string {
	if card.State == store.CardOpen {
		return "answered"
	}
	return card.State
}

func (s *Service) cardsOf(approvalID, connection string) []store.Card {
	cards, err := s.options.Store.Cards(approvalID)
	if err != nil {
		s.options.Logger.Error("the cards of an approval could not be read", slog.String("approvalId", approvalID),
			slog.Any("error", err))
		return nil
	}
	return slices.DeleteFunc(cards, func(c store.Card) bool { return c.Connection != connection })
}

func (s *Service) save(card store.Card) {
	if err := s.options.Store.SaveCard(card); err != nil {
		s.options.Logger.Error("an approval card could not be recorded", slog.String("approvalId", card.ApprovalID),
			slog.Any("error", err))
	}
}
