package signin

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// pendingDone is the kind of record that remembers a finished sign-in's state for a while, so a reload of the
// redirect page shows that it is done rather than a failure.
const pendingDone = "done"

// The outcomes the redirect page names.
const (
	outcomeSignedIn    = "signed-in"
	outcomeAlready     = "already"
	outcomeCancelled   = "cancelled"
	outcomeExpired     = "expired"
	outcomeMissing     = "missing"
	outcomeUnreachable = "unreachable"
	outcomeRefused     = "refused"
)

// Outcome is what the redirect page shows: the connection and its outcome, and the permissions missing, if any.
type Outcome struct {
	Connection string
	Kind       string
	Missing    []string
	Picker     string
}

// held is a sealed sign-in opened in the guard.
type held struct {
	Access   string `json:"access"`
	Refresh  string `json:"refresh"`
	Redirect string `json:"redirect,omitempty"`
}

// Start takes a personal link once and gives the vendor address the person's browser goes to next. The actor of the
// sign-in is the link's, set when it was minted; nothing in the request names it.
func (s *Service) Start(link string) (string, error) {
	pending, err := s.cfg.Store.TakePending(store.PendingLink, digest(link), s.cfg.Now())
	if err != nil {
		return "", errLink
	}
	state, err := randomText(s.cfg.Random, 24)
	if err != nil {
		return "", err
	}
	verifier, err := randomText(s.cfg.Random, 48)
	if err != nil {
		return "", err
	}
	row := rowKey{pending.Connection, pending.Tenant, pending.Actor}
	sealed, err := s.sealer.SealValue(verifier, append(row.bound(), "\x00verifier"...))
	if err != nil {
		return "", err
	}
	err = s.cfg.Store.SavePending(store.Pending{
		Kind: store.PendingState, Digest: digest(state), Connection: pending.Connection, Tenant: pending.Tenant,
		Actor: pending.Actor, Verifier: sealed, ExpiresAt: s.cfg.Now().Add(LinkLife),
	})
	if err != nil {
		return "", err
	}
	return s.authorizeAddress(pending.Connection, state, verifier), nil
}

var errLink = errors.New("this sign-in link has expired or was already used; ask for a new one")

// Back finishes a sign-in at the redirect: the state is taken once, the code exchanged once, the granted scopes
// checked, and only then is anything stored. A failure leaves any earlier sign-in as it was.
func (s *Service) Back(ctx context.Context, query url.Values) Outcome {
	state := query.Get("state")
	pending, err := s.cfg.Store.TakePending(store.PendingState, digest(state), s.cfg.Now())
	if err != nil {
		return s.again(state)
	}
	row := rowKey{pending.Connection, pending.Tenant, pending.Actor}
	outcome := Outcome{Connection: pending.Connection}
	if query.Get("error") != "" || query.Get("code") == "" {
		outcome.Kind = outcomeCancelled
		return outcome
	}
	verifier, err := s.sealer.OpenValue(pending.Verifier, append(row.bound(), "\x00verifier"...))
	text, ok := verifier.(string)
	if err != nil || !ok || text == "" {
		outcome.Kind = outcomeRefused
		return outcome
	}
	answer, err := s.tokens(ctx, pending.Connection, url.Values{
		"grant_type": {"authorization_code"}, "code": {query.Get("code")}, "redirect_uri": {s.RedirectAddress()},
		"code_verifier": {text},
	})
	if outcome.Kind = failed(err); outcome.Kind != "" {
		s.record("sign-in-failed", row, row.actor, outcome.Kind)
		return outcome
	}
	declared, _ := s.signIn(pending.Connection)
	if outcome.Missing = missing(declared.Scopes, scopeOf(answer), answer.Scope != nil); outcome.Missing != nil {
		outcome.Kind = outcomeMissing
		return outcome
	}
	outcome.Kind, outcome.Picker = s.finish(row, state, answer)
	return outcome
}

// finish stores the sign-in and remembers its state as done, so a reload shows it signed in; a connection that
// picks files also gets a Picker ticket.
func (s *Service) finish(row rowKey, state string, answer tokenAnswer) (string, string) {
	if err := s.save(row, answer, held{
		Access: answer.AccessToken, Refresh: answer.RefreshToken, Redirect: s.RedirectAddress(),
	}); err != nil {
		return outcomeRefused, ""
	}
	_ = s.cfg.Store.SavePending(store.Pending{
		Kind: pendingDone, Digest: digest(state), Connection: row.connection,
		Tenant: row.tenant, Actor: row.actor, ExpiresAt: s.cfg.Now().Add(LinkLife),
	})
	s.record("signed-in", row, row.actor, "")
	if declared, _ := s.signIn(row.connection); declared.Picker {
		return outcomeSignedIn, s.pickerTicket(row)
	}
	return outcomeSignedIn, ""
}

func scopeOf(answer tokenAnswer) string {
	if answer.Scope == nil {
		return ""
	}
	return *answer.Scope
}

func failed(err error) string {
	var refused *refusal
	switch {
	case err == nil:
		return ""
	case errors.As(err, &refused):
		return outcomeRefused
	}
	return outcomeUnreachable
}

// again answers a state that is not pending: a finished one shows done, anything else expired or used.
func (s *Service) again(state string) Outcome {
	done, err := s.cfg.Store.TakePending(pendingDone, digest(state), s.cfg.Now())
	if err != nil {
		return Outcome{Kind: outcomeExpired}
	}
	_ = s.cfg.Store.SavePending(done)
	return Outcome{Connection: done.Connection, Kind: outcomeAlready}
}

func (s *Service) save(row rowKey, answer tokenAnswer, tokens held) error {
	sealed, err := s.sealer.SealValue(tokens, row.bound())
	if err != nil {
		return err
	}
	scopes := strings.Fields(scopeOf(answer))
	if answer.Scope == nil {
		declared, _ := s.signIn(row.connection)
		scopes = declared.Scopes
	}
	return s.cfg.Store.SaveSignIn(store.SignIn{
		Connection: row.connection, Tenant: row.tenant, Actor: row.actor, Sealed: sealed, Scopes: scopes,
		ExpiresAt: s.expiry(row.connection, answer), At: s.cfg.Now(),
	})
}
