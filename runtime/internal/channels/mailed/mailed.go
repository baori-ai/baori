// Package mailed is the approval channel of a mail connection: it sends each approver of an approval one email with a
// confirm link of their own, beside the channels that show cards. The email says no business details, and an answer
// comes back through the confirm page alone.
package mailed

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/engine/outbox"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/mailtext"
)

// sendTimeout is how long the emails of one note may take.
const sendTimeout = time.Minute

// What notify.sent says an email did, in the words a card uses.
const (
	posted = "posted"
	failed = "failed"
)

// The reasons an email did not go: nobody the approval names has an address on the connection, the approvers file
// could not be read, or the mail server did not take it.
const (
	reasonNoAddress = "no-address"
	reasonPeople    = "approvers-file"
	reasonNotSent   = "not-sent"
)

// riskHigh is the risk whose answer asks a fresh confirmation on the full page.
const riskHigh = "high"

// People names who a slot of an approval stands for: the person of that name or everyone holding that role, each with
// their address on a connection.
type People interface {
	Mailboxes(slot, connection string) (map[string]approvers.Mailbox, error)
}

// Options wires the mail channel.
type Options struct {
	// Cards shows the notes on every other approval channel.
	Cards seams.Channels
	// Mailer seals the links and words the emails; its Sender is set for each connection.
	Mailer outbox.Mailer
	// Senders holds what sends a message, by the name of the mail connection.
	Senders map[string]outbox.Sender
	People  People
	Logger  *slog.Logger
}

// Channels tells approvers by email and hands every note on to the card channels.
type Channels struct {
	options Options
	ctx     context.Context
	stop    context.CancelFunc
	sending sync.WaitGroup
	mu      sync.Mutex
}

// New returns the mail channel over its senders.
func New(options Options) *Channels {
	ctx, stop := context.WithCancel(context.Background())
	return &Channels{options: options, ctx: ctx, stop: stop}
}

// Holds says a via key names a mail connection here, or a channel that shows cards.
func (c *Channels) Holds(connection string) bool {
	_, mails := c.options.Senders[connection]
	return mails || c.options.Cards.Holds(connection)
}

// Wait blocks until every note sent so far is mailed.
func (c *Channels) Wait() { c.sending.Wait() }

// Close stops the emails and cards in flight and waits for both.
func (c *Channels) Close() {
	c.mu.Lock()
	c.stop()
	c.mu.Unlock()
	c.sending.Wait()
	c.options.Cards.Close()
}

// Send hands the note to the card channels and mails it away from the caller. An answered or expired approval sends no
// email: an old link shows that on its page.
func (c *Channels) Send(note seams.ChannelNote, report func([]seams.CardSent)) {
	c.options.Cards.Send(note, report)
	connections := slices.DeleteFunc(slices.Sorted(maps.Keys(note.Via)), func(name string) bool {
		return c.options.Senders[name] == nil
	})
	if len(connections) == 0 || note.Kind == seams.NoteAnswered || note.Kind == seams.NoteExpired {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil {
		return
	}
	c.sending.Go(func() {
		sent := []seams.CardSent{}
		for _, connection := range connections {
			sent = append(sent, c.mail(note, connection)...)
		}
		if c.ctx.Err() == nil {
			report(sent)
		}
	})
}

func (c *Channels) mail(note seams.ChannelNote, connection string) []seams.CardSent {
	ctx, cancel := context.WithTimeout(c.ctx, sendTimeout)
	defer cancel()
	if note.Kind == seams.NoteHandedOver {
		return []seams.CardSent{c.handOver(ctx, note, connection)}
	}
	reached, err := c.reached(note.Approval.Approvers, connection)
	switch {
	case err != nil:
		return []seams.CardSent{c.lost(note, connection, "", reasonPeople, err)}
	case len(reached) == 0:
		return []seams.CardSent{c.lost(note, connection, "", reasonNoAddress, errNoAddress)}
	}
	mailer := c.options.Mailer
	mailer.Sender = c.options.Senders[connection]
	sent := make([]seams.CardSent, 0, len(reached))
	for _, name := range slices.Sorted(maps.Keys(reached)) {
		err := mailer.Send(ctx, outbox.ApprovalMail{
			Approval: note.Approval, Agent: note.Agent, Title: note.Title, High: note.Risk == riskHigh,
			To: []outbox.Addressee{{Name: name, Person: reached[name].Person, Address: reached[name].Address}},
		})
		if err != nil {
			sent = append(sent, c.lost(note, connection, name, reasonNotSent, err))
			continue
		}
		sent = append(sent, seams.CardSent{Connection: connection, To: name, Card: posted})
	}
	return sent
}

var errNoAddress = errors.New("no approver has an address on this connection in config/approvers.ts")

// reached gives each person the slots stand for once, however many of them they fill, with their address.
func (c *Channels) reached(slots []string, connection string) (map[string]approvers.Mailbox, error) {
	all := map[string]approvers.Mailbox{}
	for _, slot := range slots {
		people, err := c.options.People.Mailboxes(slot, connection)
		if err != nil {
			return nil, err
		}
		maps.Copy(all, people)
	}
	return all, nil
}

// handOver tells one person that a run was handed to their team; the via holds their address.
func (c *Channels) handOver(ctx context.Context, note seams.ChannelNote, connection string) seams.CardSent {
	to, _ := note.Via[connection].(string)
	m := c.options.Mailer
	subject, body := mailtext.HandOverText(mailtext.HandOver{
		Agent: note.Agent, Environment: m.Environment, Runtime: m.Runtime,
		Link: strings.TrimRight(m.Runtime, "/") + "/?run=" + note.Approval.RunID,
	})
	if err := c.options.Senders[connection].Send(ctx, to, subject, body); err != nil {
		return c.lost(note, connection, "", reasonNotSent, err)
	}
	return seams.CardSent{Connection: connection, Card: seams.NoteHandedOver}
}

// lost logs an email that did not go and reports it, with no address and no word of the mail server.
func (c *Channels) lost(note seams.ChannelNote, connection, to, reason string, err error) seams.CardSent {
	c.options.Logger.Warn("an approval email was not sent", slog.String("runId", note.Approval.RunID),
		slog.String("approvalId", note.Approval.ID), slog.String("connection", connection),
		slog.String("reason", reason), slog.String("error", wordless(err)))
	return seams.CardSent{Connection: connection, To: to, Card: failed, Reason: reason}
}

// wordless is what may be logged of an email that did not go: no address, and of a mail server's answer its code alone,
// as its words often name the address it refused.
func wordless(err error) string {
	if err == nil {
		return ""
	}
	text := regexp.MustCompile(`(?s)(: [45]\d{2}) .*`).ReplaceAllString(err.Error(), "$1")
	return regexp.MustCompile(`[^\s<>:,;]+@[^\s<>:,;]+`).ReplaceAllString(text, "an address")
}
