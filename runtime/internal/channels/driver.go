// Package channels shows approvals as answerable cards in chat channels, the customer's own Slack app first. A channel
// is a surface, never an authority: it carries the question and the answer, and the engine's rules decide. The engine
// reaches this package only through its Channels seam, and a driver only renders and parses: Compose builds every
// card here, so the Teams driver reuses it.
package channels

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// The kinds of a press: a button, a change submitted in the modal, or the modal closed with nothing sent.
const (
	PressApprove = "approve"
	PressRefuse  = "refuse"
	PressChange  = "change"
	PressSubmit  = "submit"
	PressClosed  = "closed"
)

// Driver is the seam a channel plugs into, a driver seam named in docs/instructions/architecture: the Slack and Teams
// live clients and their fakes satisfy it. Post gives the channel's own reference of the message,
// which the guard keeps opaque. Pressed reads a payload that the signing package has already verified.
type Driver interface {
	Post(ctx context.Context, to string, card Card) (string, error)
	Update(ctx context.Context, ref string, card Card) error
	Reply(ctx context.Context, ref, text string) error
	Ephemeral(ctx context.Context, ref, user, text string) error
	OpenChange(ctx context.Context, trigger string, card Card) error
	Pressed(body []byte) (Press, error)
	FieldErrors(problems map[string]string) []byte
}

// Press is what a person did on a card or in its modal. The approval and revision come from the card's own button or
// the modal's metadata and name nothing else; the user is the one the verified payload gives. Foreign marks a press
// from another organisation than the connection's, such as another Microsoft tenant, which is refused.
type Press struct {
	Kind     string
	User     string
	Approval string
	Revision int
	Trigger  string
	Ref      string
	Change   map[string]string
	Foreign  bool
}

// Invoker is a driver whose channel waits on each press for its answer and shows it to the presser only, as Teams
// does: the change form opens as that answer, and the reply to a press is that answer, never a call of its own.
type Invoker interface {
	Said(press Press, text string) []byte
	Form(card Card) []byte
}

// ErrNotAPress marks a verified payload that is no press of a card, such as another kind of interaction.
var ErrNotAPress = errors.New("the payload is not a press of an approval card")

// ErrOutside marks a verified press whose reply address is outside the hosts its connection may reach: it is refused
// with no call made.
var ErrOutside = errors.New("the press names a reply address outside its connection's hosts")

// SendError is a channel's refusal of a post, an update or a reply, by its reason code only, never a token or a body.
// A permanent one, such as a revoked token, a removed app or a missing scope, is not tried again; a transient one is,
// after RetryAfter when the channel names it.
type SendError struct {
	Reason     string
	Permanent  bool
	RetryAfter time.Duration
}

// Error gives the reason.
func (e *SendError) Error() string {
	return fmt.Sprintf("the channel refused the call: %s", e.Reason)
}

// reasonOf is the reason code of a failed call, never its text: a timeout or an unknown failure has a code of its own.
func reasonOf(err error) (string, bool, time.Duration) {
	var sent *SendError
	if errors.As(err, &sent) {
		return sent.Reason, sent.Permanent, sent.RetryAfter
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout", false, 0
	}
	return "unreachable", false, 0
}

// Fixtures is a driver that builds a signed press of a card, as the channel itself would send it: the Slack and
// Teams fakes, so the whole loop plays offline with no workspace.
type Fixtures interface {
	Fixture(press Press, secret string, at time.Time) (http.Header, []byte)
}
