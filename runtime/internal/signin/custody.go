package signin

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Margin is how long before its expiry an access token is renewed.
const Margin = time.Minute

// Refused is a call refused for want of a sign-in: the connection, whose sign-in it needs, and the single-use address
// that person signs in at. It carries no vendor value, state or secret.
type Refused struct {
	Connection string
	Actor      string
	Address    string
	Again      bool
}

// Error gives the one sentence run output, doctor and baori connect all show.
func (r *Refused) Error() string {
	whose := "this guard"
	if r.Actor != store.InstallationActor {
		whose = r.Actor
	}
	if r.Again {
		return fmt.Sprintf("connection %s needs %s to sign in again, because the tool refused to renew the sign-in: "+
			"open %s, then run it again", r.Connection, whose, r.Address)
	}
	return fmt.Sprintf("connection %s needs %s to sign in before it can be used: open %s, then run it again",
		r.Connection, whose, r.Address)
}

// Is matches ErrNeedsSignIn.
func (r *Refused) Is(target error) bool {
	return target == ErrNeedsSignIn
}

func (s *Service) rowOf(connection, tenant, actor string) rowKey {
	if !s.EndUser(connection) {
		actor = store.InstallationActor
	}
	return rowKey{connection, tenant, actor}
}

func (s *Service) refuse(row rowKey, again bool) error {
	address, err := s.MintLink(row.connection, row.tenant, row.actor)
	if err != nil {
		return fmt.Errorf("%w: connection %s needs a sign-in, and no sign-in link could be made: %w", ErrNeedsSignIn,
			row.connection, err)
	}
	return &Refused{Connection: row.connection, Actor: row.actor, Address: address, Again: again}
}

func (s *Service) open(row rowKey, sealed store.SignIn) (held, error) {
	var tokens held
	opened, err := s.sealer.OpenValue(sealed.Sealed, row.bound())
	fields, ok := opened.(map[string]any)
	if err != nil || !ok {
		return held{}, errors.New("the stored sign-in does not open under this guard's key")
	}
	tokens.Access, _ = fields["access"].(string)
	tokens.Refresh, _ = fields["refresh"].(string)
	return tokens, nil
}

// Token gives the access token a call of the connection uses, for the tenant and actor of the run: the
// installation's for a connection that does not belong to the end user, else that person's and no one else's. A
// token inside the margin is renewed first, once, under the row's lock.
func (s *Service) Token(ctx context.Context, connection, tenant, actor string) (string, error) {
	row := s.rowOf(connection, tenant, actor)
	found, err := s.cfg.Store.ReadSignIn(row.connection, row.tenant, row.actor)
	if errors.Is(err, store.ErrNotFound) {
		return "", s.refuse(row, false)
	}
	if err != nil {
		return "", err
	}
	if found.NeedsSignIn {
		return "", s.refuse(row, true)
	}
	tokens, err := s.open(row, found)
	if err != nil {
		return "", err
	}
	if s.cfg.Now().Before(found.ExpiresAt.Add(-Margin)) {
		return tokens.Access, nil
	}
	return s.renew(ctx, row, tokens.Access)
}

// Renew renews a token the vendor answered 401 to, once: a token another run already renewed is given as it is.
func (s *Service) Renew(ctx context.Context, connection, tenant, actor, used string) (string, error) {
	return s.renew(ctx, s.rowOf(connection, tenant, actor), used)
}

// Refuse gives the sign-in sentence for a call the vendor refused again after its one renewal.
func (s *Service) Refuse(connection, tenant, actor string) error {
	return s.refuse(s.rowOf(connection, tenant, actor), true)
}

// Secrets lists the tokens of a sign-in, for a caller that scrubs them from what it writes.
func (s *Service) Secrets(connection, tenant, actor string) []string {
	row := s.rowOf(connection, tenant, actor)
	found, err := s.cfg.Store.ReadSignIn(row.connection, row.tenant, row.actor)
	if err != nil {
		return nil
	}
	tokens, err := s.open(row, found)
	if err != nil {
		return nil
	}
	return []string{tokens.Access, tokens.Refresh}
}

// rowLocks hold one lock per row in this process, a channel so a waiting run can give up with its context.
type rowLocks struct {
	mu   sync.Mutex
	rows map[string]chan struct{}
}

func (l *rowLocks) of(row rowKey) chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rows == nil {
		l.rows = map[string]chan struct{}{}
	}
	key := string(row.bound())
	if l.rows[key] == nil {
		l.rows[key] = make(chan struct{}, 1)
	}
	return l.rows[key]
}
