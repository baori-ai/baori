package mailed_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/channels/mailed"
	"github.com/baori-ai/baori/runtime/internal/engine/outbox"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	mailConnection = "mail"
	leadRole       = "lead"
	saraName       = "sara"
	chatConnection = "slack"
	saraAddress    = "sara@shop.example"
	notSent        = "not-sent"
)

// cards is the other channels: it holds slack and counts the notes it is handed.
type cards struct {
	mu     sync.Mutex
	kinds  []string
	closed bool
}

func (c *cards) Send(note seams.ChannelNote, _ func([]seams.CardSent)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.kinds = append(c.kinds, note.Kind)
}
func (c *cards) Holds(connection string) bool { return connection == chatConnection }
func (c *cards) Close()                       { c.closed = true }

type message struct{ to, subject, body string }

// box keeps what was sent, or refuses every message for one address.
type box struct {
	mu     sync.Mutex
	refuse string
	err    error
	sent   []message
}

func (b *box) Send(_ context.Context, to, subject, body string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if to == b.refuse {
		return b.err
	}
	b.sent = append(b.sent, message{to, subject, body})
	return nil
}

type people struct{ err error }

func (p people) Mailboxes(slot, _ string) (map[string]approvers.Mailbox, error) {
	if slot != leadRole && slot != saraName {
		return nil, p.err
	}
	return map[string]approvers.Mailbox{
		"ann": {Address: "ann@shop.example"}, saraName: {Address: saraAddress, Person: "shop#1"},
	}, p.err
}

type rig struct {
	mails *mailed.Channels
	cards *cards
	box   *box
	log   *bytes.Buffer
}

func newRig(t *testing.T, refuse string, broken error) rig {
	t.Helper()
	links, err := mailconfirm.NewLinks([]byte(strings.Repeat("k", mailconfirm.KeySize)))
	if err != nil {
		t.Fatal(err)
	}
	r := rig{cards: &cards{}, box: &box{refuse: refuse, err: errors.New("550 no such mailbox")}, log: &bytes.Buffer{}}
	r.mails = mailed.New(mailed.Options{
		Cards: r.cards, Senders: map[string]outbox.Sender{mailConnection: r.box}, People: people{broken},
		Logger: slog.New(slog.NewTextHandler(r.log, nil)),
		Mailer: outbox.Mailer{Links: links, Now: time.Now, Runtime: "https://ops.shop.example/", Environment: "production"},
	})
	return r
}

// told sends one note and gives what the channel reported once the emails went.
func (r rig) told(note seams.ChannelNote) []seams.CardSent {
	var got []seams.CardSent
	r.mails.Send(note, func(sent []seams.CardSent) { got = sent })
	r.mails.Wait()
	return got
}

func noteOf(kind string, slots ...string) seams.ChannelNote {
	return seams.ChannelNote{
		Kind: kind, Agent: "refund", Title: "Refund order 1042", Risk: "high",
		Approval: store.Approval{ID: "apr_1", RunID: "run_1", Approvers: slots},
		Via:      map[string]any{mailConnection: saraAddress, chatConnection: "#ops"},
	}
}

func TestAC154EachApproverOfTheSlotsGetsOneEmailAndTheCardsGetEveryNote(t *testing.T) {
	r := newRig(t, "", nil)
	got := r.told(noteOf(seams.NoteRequested, leadRole, saraName))
	if len(r.box.sent) != 2 || r.box.sent[0].to != "ann@shop.example" || r.box.sent[1].to != saraAddress {
		t.Fatalf("got %+v, want one email for ann and one for sara", r.box.sent)
	}
	if len(got) != 2 || got[0] != (seams.CardSent{Connection: mailConnection, To: "ann", Card: "posted"}) {
		t.Errorf("reported %+v, want both emails posted, by name", got)
	}
	for _, kind := range []string{seams.NoteAnswered, seams.NoteExpired} {
		if r.told(noteOf(kind, leadRole)); len(r.box.sent) != 2 {
			t.Errorf("an %s approval sent an email", kind)
		}
	}
	if len(r.cards.kinds) != 3 {
		t.Errorf("the cards were told %v, want every note", r.cards.kinds)
	}
	other := noteOf(seams.NoteRequested, leadRole)
	other.Via = map[string]any{chatConnection: "#ops"}
	if r.told(other); len(r.box.sent) != 2 {
		t.Error("an approval that names no mail connection sent an email")
	}
}

func TestAC154AnEmailThatDidNotGoIsReportedWithItsReasonAndNoAddress(t *testing.T) {
	cases := map[string]struct {
		refuse string
		broken error
		slot   string
		want   seams.CardSent
	}{
		"nobody has an address": {"", nil, "nobody", seams.CardSent{Reason: "no-address"}},
		"no readable file":      {"", approvers.ErrInvalid, leadRole, seams.CardSent{Reason: "approvers-file"}},
		"a refused address":     {saraAddress, nil, leadRole, seams.CardSent{To: saraName, Reason: notSent}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, c.refuse, c.broken)
			got := r.told(noteOf(seams.NoteRequested, c.slot))
			c.want.Connection, c.want.Card = mailConnection, "failed"
			if len(got) == 0 || got[len(got)-1] != c.want {
				t.Errorf("reported %+v, want %+v last", got, c.want)
			}
		})
	}
}

// The mail server's own words name the address it refused, so the log holds its code and none of its words. A failure
// with no answer of a mail server is logged as it is, without an address.
func TestAnEmailThatDidNotGoPutsNoAddressInTheLog(t *testing.T) {
	for said, wanted := range map[string]string{
		"the SMTP server refused a recipient: 550 <" + saraAddress + "> unknown user": "refused a recipient: 550\"",
		"refused the sender ann@shop.example: 553 5.7.1 unknown user\nnot yours":      "the sender an address: 553\"",
		"dial tcp 10.0.0.1:587: no route for " + saraAddress:                          "no route for an address",
	} {
		r := newRig(t, saraAddress, nil)
		r.box.err = errors.New(said)
		if got := r.told(noteOf(seams.NoteRequested, leadRole)); got[len(got)-1].Reason != notSent {
			t.Fatalf("reported %+v, want an email that was not sent", got)
		}
		if text := r.log.String(); !strings.Contains(text, wanted) || strings.Contains(text, "shop.example") ||
			strings.Contains(text, "unknown user") {
			t.Errorf("the log says %s, want %s", text, wanted)
		}
	}
}

func TestAHandedOverRunMailsOnePersonALinkToTheRun(t *testing.T) {
	r := newRig(t, "", nil)
	got := r.told(noteOf(seams.NoteHandedOver))
	if len(got) != 1 || got[0].Card != seams.NoteHandedOver || len(r.box.sent) != 1 ||
		!strings.Contains(r.box.sent[0].body, "https://ops.shop.example/?run=run_1\n") {
		t.Fatalf("reported %+v and sent %+v, want one email that links to the run", got, r.box.sent)
	}
	refused := newRig(t, saraAddress, nil).told(noteOf(seams.NoteHandedOver))
	if len(refused) != 1 || refused[0].Reason != notSent {
		t.Errorf("reported %+v, want the hand-over email not sent", refused)
	}
}

func TestAClosedMailChannelSendsNothingMore(t *testing.T) {
	r := newRig(t, "", nil)
	if !r.mails.Holds(mailConnection) || !r.mails.Holds(chatConnection) || r.mails.Holds("teams") {
		t.Error("the channel holds something else than its mail connection and the cards")
	}
	r.mails.Close()
	if r.told(noteOf(seams.NoteRequested, leadRole)); len(r.box.sent) != 0 || !r.cards.closed {
		t.Errorf("a closed channel sent %+v, cards closed %v", r.box.sent, r.cards.closed)
	}
}
