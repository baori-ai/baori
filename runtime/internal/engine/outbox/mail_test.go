package outbox_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/outbox"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// annAddress is the first approver's address.
const annAddress = "ann@example.com"

type sent struct{ to, subject, body string }

type sender struct {
	sent   []sent
	refuse string
}

func (s *sender) Send(_ context.Context, to, subject, body string) error {
	if to == s.refuse {
		return errors.New("the server refused the recipient")
	}
	s.sent = append(s.sent, sent{to: to, subject: subject, body: body})
	return nil
}

func mailer(t *testing.T, s *sender, life time.Duration) (outbox.Mailer, *mailconfirm.Links) {
	t.Helper()
	links, err := mailconfirm.NewLinks([]byte(strings.Repeat("m", mailconfirm.KeySize)))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	return outbox.Mailer{
		Links: links, Sender: s, Now: func() time.Time { return now }, Runtime: "https://ops.example.com/",
		Environment: "production", LinkLife: life,
	}, links
}

func approvalMail(expires time.Time) outbox.ApprovalMail {
	return outbox.ApprovalMail{
		Approval: store.Approval{
			ID: "apr-1", RunID: "run-7", ExpiresAt: expires, Shows: map[string]any{"amount": 140},
		},
		Agent: "refund", Title: "Refund order 1042", High: true,
		To: []outbox.Addressee{
			{Name: "ann", Person: "egret#ann", Address: annAddress},
			{Name: "bob", Address: "bob@example.com"},
		},
	}
}

// @obligation AC-91
func TestEachApproverGetsTheirOwnLinkAndNoBusinessDetails(t *testing.T) {
	s := &sender{}
	m, links := mailer(t, s, 0)
	if err := m.Send(context.Background(), approvalMail(time.Time{})); err != nil {
		t.Fatal(err)
	}
	if len(s.sent) != 2 || s.sent[0].to != annAddress || s.sent[1].to != "bob@example.com" {
		t.Fatalf("sent %+v", s.sent)
	}
	for _, one := range s.sent {
		checkPlain(t, one)
	}
	checkLink(t, links, s.sent[0].body, m.Now().Add(outbox.DefaultLinkLife))
	m.Details = true
	s.sent = nil
	_ = m.Send(context.Background(), approvalMail(time.Time{}))
	detailed := s.sent[0].body
	if !strings.Contains(detailed, "It asks: Refund order 1042") || !strings.Contains(detailed, "amount: 140") {
		t.Errorf("the email with details lacks them: %s", s.sent[0].body)
	}
}

func TestALinkNeverOutlivesTheApprovalAndAFailedSendLeavesTheRest(t *testing.T) {
	s := &sender{refuse: annAddress}
	m, links := mailer(t, s, time.Hour)
	deadline := m.Now().Add(10 * time.Minute)
	err := m.Send(context.Background(), approvalMail(deadline))
	if err == nil || !strings.Contains(err.Error(), "the approval email to ann was not sent") || len(s.sent) != 1 {
		t.Fatalf("got %v and sent %+v", err, s.sent)
	}
	_, token, _ := strings.Cut(s.sent[0].body, "/approve/")
	token, _, _ = strings.Cut(token, "\n")
	if link, _ := links.Open(token); !link.Expires.Equal(deadline) {
		t.Fatalf("the link expires at %v, want the approval's deadline %v", link.Expires, deadline)
	}
	later := approvalMail(m.Now().Add(48 * time.Hour))
	s.sent, s.refuse = nil, ""
	_ = m.Send(context.Background(), later)
	_, token, _ = strings.Cut(s.sent[0].body, "/approve/")
	token, _, _ = strings.Cut(token, "\n")
	if link, _ := links.Open(token); !link.Expires.Equal(m.Now().Add(time.Hour)) {
		t.Fatalf("the link expires at %v, want its life", link.Expires)
	}
}

func checkPlain(t *testing.T, one sent) {
	t.Helper()
	if strings.Contains(one.body, "Refund order") || strings.Contains(one.body, "140") ||
		one.subject != "An approval is waiting in refund, production" {
		t.Errorf("the email carries business details: %s %s", one.subject, one.body)
	}
}

func checkLink(t *testing.T, links *mailconfirm.Links, body string, expires time.Time) {
	t.Helper()
	_, token, _ := strings.Cut(body, "https://ops.example.com/approve/")
	token, _, _ = strings.Cut(token, "\n")
	link, err := links.Open(token)
	if err != nil || link.Approval != "apr-1" || link.Run != "run-7" || link.To != "ann" || link.Person != "egret#ann" ||
		!link.High || link.Title != "Refund order 1042" || !link.Expires.Equal(expires) {
		t.Fatalf("the link is %+v (%v)", link, err)
	}
}

// @obligation AC-1201
func TestAC1201TheLinkCarriesTheRevisionOfTheValuesTheEmailShowed(t *testing.T) {
	s := &sender{}
	m, links := mailer(t, s, 0)
	mail := approvalMail(time.Time{})
	mail.Approval.Revision = 3
	if err := m.Send(context.Background(), mail); err != nil {
		t.Fatal(err)
	}
	_, token, _ := strings.Cut(s.sent[0].body, "/approve/")
	token, _, _ = strings.Cut(token, "\n")
	if link, err := links.Open(token); err != nil || link.Revision != 3 {
		t.Fatalf("the link is %+v (%v), want revision 3", link, err)
	}
}
