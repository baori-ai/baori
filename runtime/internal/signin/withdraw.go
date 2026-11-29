package signin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The vendor's part of a withdrawal.
const (
	RevokeDone        = "revoked"
	RevokeUnreachable = "unreachable"
	RevokeNone        = "none"
	RevokeUnopened    = "unopened"
)

// revokeLine says on the person's withdrawal page what the vendor's part of it was, when there is more to say.
func revokeLine(revoke string) string {
	const settings = "remove Baori's access in the tool's own settings to end it there too."
	switch revoke {
	case RevokeUnreachable:
		return "The tool could not be reached to revoke the sign-in, so the guard deleted its copy; you may also " +
			"remove Baori's access in the tool's own settings."
	case RevokeNone:
		return "The tool offers no way for the guard to revoke the sign-in, so the guard deleted its copy; " + settings
	case RevokeUnopened:
		return "The guard could not read its copy of the sign-in to revoke it at the tool, so it deleted it; " + settings
	}
	return ""
}

// Withdrawal says whether a sign-in was there and what the vendor's revoke did. The local row is gone either way, or
// on fakes, after a single withdrawal, kept marked needs-sign-in.
type Withdrawal struct {
	Found  bool
	Revoke string
}

// Withdraw removes one sign-in for good: it revokes at the vendor where the package declares a revoke address,
// once, through the fence, and deletes the row whatever the vendor said. On fakes it keeps the row marked
// needs-sign-in instead, so a fakes run of that person is refused until they sign in again.
func (s *Service) Withdraw(ctx context.Context, connection, tenant, actor, who string) (Withdrawal, error) {
	return s.withdraw(ctx, connection, tenant, actor, who, s.cfg.Fakes)
}

// withdraw withdraws one sign-in, keeping its row marked needs-sign-in when keep says so. WithdrawAll never keeps one.
func (s *Service) withdraw(ctx context.Context, connection, tenant, actor, who string, keep bool) (Withdrawal, error) {
	row := s.rowOf(connection, tenant, actor)
	found, err := s.cfg.Store.ReadSignIn(row.connection, row.tenant, row.actor)
	if errors.Is(err, store.ErrNotFound) {
		return Withdrawal{Revoke: RevokeNone}, nil
	}
	if err != nil {
		return Withdrawal{}, err
	}
	done := Withdrawal{Found: true, Revoke: s.revoke(ctx, row, found)}
	if err := s.drop(row, found, keep); err != nil {
		return Withdrawal{}, err
	}
	s.record("withdrawn", row, who, done.Revoke)
	return done, nil
}

// drop deletes a withdrawn row, or when kept marks it needs-sign-in. A fakes row a new sign-in replaced meanwhile is
// left as that sign-in made it.
func (s *Service) drop(row rowKey, found store.SignIn, keep bool) error {
	if !keep {
		_, err := s.cfg.Store.DeleteSignIn(row.connection, row.tenant, row.actor)
		return err
	}
	err := s.cfg.Store.MarkNeedsSignIn(row.connection, row.tenant, row.actor, found.Sealed)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

// revoke asks the vendor to revoke the sign-in once, through the fence, where the package declares a revoke address
// and the guard can read its copy, and says what came of it.
func (s *Service) revoke(ctx context.Context, row rowKey, found store.SignIn) string {
	declared, _ := s.signIn(row.connection)
	if declared.Revoke == "" || s.cfg.Fakes {
		return RevokeNone
	}
	tokens, err := s.open(row, found)
	if err != nil {
		return RevokeUnopened
	}
	if declared.RevokeMethod == connections.RevokeDelete {
		return s.revokeCurrent(ctx, row.connection, declared, tokens.Access)
	}
	form := url.Values{"token": {tokens.Refresh}, "client_id": {s.clientID(row.connection)}}
	form.Set("client_secret", s.clientSecret(row.connection))
	if _, err := s.post(ctx, row.connection, declared.Revoke, form); err != nil {
		return RevokeUnreachable
	}
	return RevokeDone
}

// revokeCurrent asks a vendor with no RFC 7009 address to revoke the access token, once, through the fence. Any
// answer but a success is reported as not reached, and the row is deleted all the same.
func (s *Service) revokeCurrent(ctx context.Context, connection string, declared connections.SignIn, access string,
) string {
	ctx, cancel := context.WithTimeout(ctx, s.timeout(connection))
	defer cancel()
	request, err := s.deleteRequest(ctx, connection, declared, access)
	if err != nil {
		return RevokeUnreachable
	}
	response, err := s.cfg.Network(connection).RoundTrip(request)
	if err != nil {
		return RevokeUnreachable
	}
	_ = response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return RevokeUnreachable
	}
	return RevokeDone
}

// WithdrawAll withdraws every sign-in of a tenant on one connection, or on all when connection is empty, as removing
// a connection or erasing a tenant does.
func (s *Service) WithdrawAll(ctx context.Context, connection, tenant, who string) (int, error) {
	count := 0
	for name := range s.cfg.Table.Connections {
		if connection == "" || name == connection {
			count += s.withdrawEach(ctx, name, tenant, who)
		}
	}
	gone, err := s.cfg.Store.DeleteSignIns(connection, tenant)
	return count + gone, err
}

// Prune withdraws every sign-in of a connection the table no longer holds, as removing the connection does.
func (s *Service) Prune(ctx context.Context, tenant, who string) int {
	counts, err := s.cfg.Store.CountSignIns(tenant)
	if err != nil {
		return 0
	}
	gone := 0
	for _, count := range counts {
		if _, ok := s.cfg.Table.Connections[count.Connection]; !ok {
			removed, _ := s.WithdrawAll(ctx, count.Connection, tenant, who)
			gone += removed
		}
	}
	return gone
}

func (s *Service) withdrawEach(ctx context.Context, connection, tenant, who string) int {
	count, after := 0, ""
	for {
		rows, err := s.cfg.Store.ListSignIns(connection, tenant, after, 100)
		if err != nil || len(rows) == 0 {
			return count
		}
		for _, row := range rows {
			if _, err := s.withdraw(ctx, connection, tenant, row.Actor, who, false); err == nil {
				count++
			}
			after = row.Actor
		}
	}
}

// withdrawPost is the person withdrawing their own sign-in on the page their link opens. The link names whose; a
// link of A never withdraws B's.
func (s *Service) withdrawPost(w http.ResponseWriter, r *http.Request) {
	pending, err := s.cfg.Store.TakePending(store.PendingLink, digest(r.PostFormValue("link")), s.cfg.Now())
	if err != nil {
		render(w, http.StatusGone, outcomePage(Outcome{Kind: outcomeExpired}), "")
		return
	}
	done, err := s.Withdraw(context.WithoutCancel(r.Context()), pending.Connection, pending.Tenant, pending.Actor,
		pending.Actor)
	if err != nil {
		render(w, http.StatusInternalServerError, page{
			Title: "Withdrawal did not complete",
			Lines: []string{"The guard could not remove the sign-in; try again with a new link."},
		}, "")
		return
	}
	lines := []string{"You are signed out of " + pending.Connection + ". The next call that needs you will ask " +
		"you to sign in again."}
	if line := revokeLine(done.Revoke); line != "" && done.Found && !s.cfg.Fakes {
		lines = append(lines, line)
	}
	render(w, http.StatusOK, page{Title: "Signed out", Lines: lines}, "")
}

// deleteRequest is the DELETE a vendor revokes at: the access token after Bearer, or, for client-basic, the client's
// basic auth with the access token in a JSON body, the client id in the address and the connection's fixed headers.
func (s *Service) deleteRequest(ctx context.Context, connection string, declared connections.SignIn, access string) (
	*http.Request, error,
) {
	if declared.RevokeAuth != connections.RevokeClientBasic {
		request, err := http.NewRequestWithContext(ctx, http.MethodDelete, declared.Revoke, http.NoBody)
		if err == nil {
			request.Header.Set("Authorization", "Bearer "+access)
		}
		return request, err
	}
	id := s.clientID(connection)
	body, err := json.Marshal(map[string]string{"access_token": access})
	if err != nil {
		return nil, err
	}
	address := strings.ReplaceAll(declared.Revoke, "{client_id}", url.PathEscape(id))
	request, err := http.NewRequestWithContext(ctx, http.MethodDelete, address, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for name, fixed := range s.cfg.Table.Connections[connection].Headers {
		request.Header.Set(name, fixed)
	}
	request.SetBasicAuth(id, s.clientSecret(connection))
	request.Header.Set("Content-Type", "application/json")
	return request, nil
}
