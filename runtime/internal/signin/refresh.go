package signin

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// lease is how long a refresh lock is held before another run may take it over.
const lease = time.Minute

// waitStep is how often a run waiting on another guard's refresh looks at the row again.
const waitStep = 250 * time.Millisecond

// renew refreshes a row's token once under the process lock and the store lock. A run that finds the token changed
// since the one it used takes the new one and asks the vendor nothing.
func (s *Service) renew(ctx context.Context, row rowKey, used string) (string, error) {
	local := s.locks.of(row)
	select {
	case local <- struct{}{}:
	case <-ctx.Done():
		return "", fmt.Errorf("%w: another run was renewing the sign-in and this call stopped waiting", ErrTryAgain)
	}
	defer func() { <-local }()
	for {
		token, done, err := s.tryRenew(ctx, row, used)
		if done || err != nil {
			return token, err
		}
		if err := s.wait(ctx); err != nil {
			return "", err
		}
	}
}

// tryRenew gives a token another run renewed, or renews it when it takes the store lock; done is false when another
// guard holds the lock. The row is read again under the lock, so a renewal another guard finished between the first
// read and the lock is taken as it is and the vendor is not asked.
func (s *Service) tryRenew(ctx context.Context, row rowKey, used string) (string, bool, error) {
	if _, _, token, err := s.current(row, used); token != "" || err != nil {
		return token, true, err
	}
	took, err := s.cfg.Store.LockSignIn(row.connection, row.tenant, row.actor, s.holder, s.cfg.Now(),
		s.cfg.Now().Add(lease))
	if err != nil || !took {
		return "", err != nil, err
	}
	defer func() { _ = s.cfg.Store.UnlockSignIn(row.connection, row.tenant, row.actor, s.holder) }()
	found, tokens, token, err := s.current(row, used)
	if token != "" || err != nil {
		return token, true, err
	}
	token, err = s.refresh(ctx, row, found, tokens)
	return token, true, err
}

// current reads the row and gives its token when another run already renewed it, else the row to renew.
func (s *Service) current(row rowKey, used string) (store.SignIn, held, string, error) {
	found, err := s.cfg.Store.ReadSignIn(row.connection, row.tenant, row.actor)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return found, held{}, "", s.refuse(row, false)
	case err != nil:
		return found, held{}, "", err
	case found.NeedsSignIn:
		return found, held{}, "", s.refuse(row, true)
	}
	tokens, err := s.open(row, found)
	if err != nil {
		return found, held{}, "", err
	}
	if tokens.Access != used && s.cfg.Now().Before(found.ExpiresAt.Add(-Margin)) {
		return found, tokens, tokens.Access, nil
	}
	return found, tokens, "", nil
}

func (s *Service) wait(ctx context.Context) error {
	timer := time.NewTimer(waitStep)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%w: another run was renewing the sign-in and this call stopped waiting", ErrTryAgain)
	}
}

// refresh asks the vendor for a new token. A refusal marks the row as needing sign-in in one write and refuses the
// call with the address, as a lost answer does for a vendor that rotates its refresh token; a vendor that is down
// refuses the call with a try-again sentence and leaves the row signed in.
// A rotated refresh token replaces the old one in the same sealed write as the new access token. Both writes land only
// on the row read: when the person withdrew and signed in again meanwhile, the answer is dropped and the new row used.
func (s *Service) refresh(ctx context.Context, row rowKey, found store.SignIn, tokens held) (string, error) {
	answer, err := s.tokens(ctx, row.connection, url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {tokens.Refresh},
	})
	var refused *refusal
	if errors.As(err, &refused) {
		s.record("refresh-refused", row, "guard", refused.code)
		return s.lapse(row, found)
	}
	if errors.Is(err, context.DeadlineExceeded) && s.rotates(row.connection) {
		s.record("refresh-lost", row, "guard", "lost")
		return s.lapse(row, found)
	}
	if err != nil {
		s.record("refresh-failed", row, "guard", "unreachable")
		return "", fmt.Errorf("%w: connection %s could not renew its sign-in because the tool did not answer; "+
			"try again in a moment", ErrTryAgain, row.connection)
	}
	renewed := held{Access: answer.AccessToken, Refresh: tokens.Refresh, Redirect: tokens.Redirect}
	if answer.RefreshToken != "" {
		renewed.Refresh = answer.RefreshToken
	}
	sealed, err := s.sealer.SealValue(renewed, row.bound())
	if err != nil {
		return "", err
	}
	was := found.Sealed
	found.Sealed, found.ExpiresAt = sealed, s.expiry(row.connection, answer)
	if err := s.cfg.Store.RenewSignIn(found, was); errors.Is(err, store.ErrNotFound) {
		return s.replaced(row)
	} else if err != nil {
		return "", err
	}
	return renewed.Access, nil
}

// rotates says whether the connection's vendor replaces the refresh token on every renewal.
func (s *Service) rotates(connection string) bool {
	declared, _ := s.signIn(connection)
	return declared.RotatesRefresh
}

// lapse marks the row read as needing sign-in, as a refused renewal or one whose answer was lost does, since the
// refresh token it sent may be spent; a row signed in again meanwhile is left as it is.
func (s *Service) lapse(row rowKey, found store.SignIn) (string, error) {
	if err := s.cfg.Store.MarkNeedsSignIn(row.connection, row.tenant, row.actor, found.Sealed); errors.Is(err,
		store.ErrNotFound) {
		return s.replaced(row)
	}
	return "", s.refuse(row, true)
}

// replaced gives the token of the row as it is now, after a refresh found the row it read withdrawn or signed in
// again; a row that is gone or needs sign-in refuses the call as any read would.
func (s *Service) replaced(row rowKey) (string, error) {
	_, tokens, _, err := s.current(row, "")
	return tokens.Access, err
}
