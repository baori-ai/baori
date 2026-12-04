package outbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/mailtext"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// DefaultLinkLife is how long an approval email link works when the mailer names no life and the approval no deadline.
const DefaultLinkLife = 24 * time.Hour

// Sender sends one plain text message through the customer's mail connection.
type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

// Addressee is one approver an approval email goes to: the approver's name, the signed-in person they confirm as,
// and their address.
type Addressee struct {
	Name    string
	Person  string
	Address string
}

// ApprovalMail is one approval to tell by email: the approval, its agent and title, whether it is high risk, and who
// it goes to.
type ApprovalMail struct {
	Approval store.Approval
	Agent    string
	Title    string
	High     bool
	To       []Addressee
}

// Mailer sends approval emails, each with its own confirm link, through the customer's mail connection. Runtime is the
// runtime's own address the links open on; Details switches business details on, off by default.
type Mailer struct {
	Links       *mailconfirm.Links
	Sender      Sender
	Now         func() time.Time
	Runtime     string
	Environment string
	Details     bool
	LinkLife    time.Duration
}

// expires is when a link sent now stops working: after its life, or at the approval's deadline when that is sooner.
func (m Mailer) expires(approval store.Approval) time.Time {
	life := m.LinkLife
	if life <= 0 {
		life = DefaultLinkLife
	}
	end := m.Now().Add(life)
	if !approval.ExpiresAt.IsZero() && approval.ExpiresAt.Before(end) {
		end = approval.ExpiresAt
	}
	return end
}

// Send sends one email per addressee and gives every send that failed, joined; the others are still sent.
func (m Mailer) Send(ctx context.Context, mail ApprovalMail) error {
	expires := m.expires(mail.Approval)
	failed := []error{}
	for _, to := range mail.To {
		token, err := m.Links.Seal(mailconfirm.Link{
			Approval: mail.Approval.ID, Run: mail.Approval.RunID, To: to.Name, Person: to.Person, Title: mail.Title,
			High: mail.High, Revision: mail.Approval.Revision, Expires: expires,
		})
		if err == nil {
			subject, body := mailtext.ApprovalText(mailtext.Approval{
				Agent: mail.Agent, Environment: m.Environment, Runtime: m.Runtime,
				Link: strings.TrimSuffix(m.Runtime, "/") + mailconfirm.Prefix + token, Expires: expires,
				Details: m.Details, Title: mail.Title, Shows: mail.Approval.Shows,
			})
			err = m.Sender.Send(ctx, to.Address, subject, body)
		}
		if err != nil {
			failed = append(failed, fmt.Errorf("the approval email to %s was not sent: %w", to.Name, err))
		}
	}
	return errors.Join(failed...)
}
