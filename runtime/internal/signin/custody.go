package signin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Margin is how long before its expiry an access token is renewed.
const Margin = time.Minute

// Refused is a call refused for want of a sign-in: the connection, whose sign-in it needs, and the single-use address
// that person signs in at. Withdrawn says the sign-in was withdrawn on fakes, so the person signs in again for that
// reason. It carries no vendor value, state or secret.
type Refused struct {
	Connection string
	Actor      string
	Address    string
	Again      bool
	Withdrawn  bool
}

// Error gives the one sentence run output, doctor and baori connect all show.
func (r *Refused) Error() string {
	whose := "this guard"
	if r.Actor != store.InstallationActor {
		whose = events.SubjectName(r.Actor)
	}
	if r.Withdrawn {
		return fmt.Sprintf("connection %s needs %s to sign in again, because the sign-in was withdrawn: "+
			"open %s, then start the run again", r.Connection, whose, r.Address)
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
	if row.actor == "" {
		return noPerson(row.connection)
	}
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
	tokens.Redirect, _ = fields["redirect"].(string)
	return tokens, nil
}

// Token gives the access token a call of the connection uses, for the tenant and actor of the run: the
// installation's for a connection that does not belong to the end user, else that person's and no one else's. A
// token inside the margin is renewed first, once, under the row's lock.
func (s *Service) Token(ctx context.Context, connection, tenant, actor string) (string, error) {
	row := s.rowOf(connection, tenant, actor)
	if row.actor == "" {
		return "", noPerson(connection)
	}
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

// Held says whether a fakes run may call a connection that belongs to the end user for its person. It reads the row
// Token reads live: a row a withdrawal on fakes marked needs-sign-in is refused, asking the person to sign in again.
// A connection that is not the end user's, a run with no person and a person with no row all pass, as fakes ran
// before; a sign-in made again replaces the marked row, so the next run passes.
func (s *Service) Held(connection, tenant, actor string) error {
	if !s.EndUser(connection) || actor == "" {
		return nil
	}
	row := s.rowOf(connection, tenant, actor)
	found, err := s.cfg.Store.ReadSignIn(row.connection, row.tenant, row.actor)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("the guard could not read the sign-in of %s on connection %s: %w; check that the guard's "+
			"store can be read, then start the run again", row.actor, row.connection, err)
	}
	if !found.NeedsSignIn {
		return nil
	}
	refused := s.refuse(row, false)
	var asked *Refused
	if errors.As(refused, &asked) {
		asked.Withdrawn = true
	}
	return refused
}

// Renew renews a token the vendor answered 401 to, once: a token another run already renewed is given as it is.
func (s *Service) Renew(ctx context.Context, connection, tenant, actor, used string) (string, error) {
	row := s.rowOf(connection, tenant, actor)
	if row.actor == "" {
		return "", noPerson(connection)
	}
	return s.renew(ctx, row, used)
}

// noPerson refuses a call of a connection that belongs to the end user from a run that has no person, a run with no
// key, a system run or a dev run, which never selects or mints a personal sign-in.
func noPerson(connection string) error {
	return fmt.Errorf("%w: connection %s uses the sign-in of the person who runs the agent, and this run has no "+
		"person; start it with a person's key", ErrNeedsSignIn, connection)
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

// The states doctor shows a sign-in in.
const (
	StateSignedIn = "signed-in"
	StateExpiring = "expiring"
	StateNeeds    = "needs-sign-in"
	StatePeople   = "people"
)

// State is one person-sign-in connection as doctor shows it: an installation sign-in's state, with when its access
// token expires or the address to sign in at, and whether it was made under another redirect address; or, for a
// connection that belongs to the end user, how many people are signed in, never who.
type State struct {
	Connection string     `json:"connection"`
	State      string     `json:"state"`
	Expires    *time.Time `json:"expires,omitempty"`
	Address    string     `json:"address,omitempty"`
	Mismatch   bool       `json:"redirectMismatch,omitempty"`
	People     int        `json:"people,omitempty"`
}

// States gives the state of every connection that signs in by a person, by name.
func (s *Service) States(tenant string, people map[string]int) []State {
	var states []State
	for _, name := range slices.Sorted(maps.Keys(s.cfg.Table.Connections)) {
		if _, ok := s.signIn(name); !ok {
			continue
		}
		if s.EndUser(name) {
			states = append(states, State{Connection: name, State: StatePeople, People: people[name]})
			continue
		}
		states = append(states, s.stateOf(rowKey{name, tenant, store.InstallationActor}, true))
	}
	return states
}

// StateOf gives one sign-in's state with no sign-in address, for a caller that waits for a person to sign in.
func (s *Service) StateOf(connection, tenant, actor string) State {
	return s.stateOf(s.rowOf(connection, tenant, actor), false)
}

func (s *Service) stateOf(row rowKey, mint bool) State {
	shown := State{Connection: row.connection, State: StateNeeds}
	found, err := s.cfg.Store.ReadSignIn(row.connection, row.tenant, row.actor)
	tokens, opened := s.open(row, found)
	if err != nil || found.NeedsSignIn || opened != nil {
		if mint {
			shown.Address, _ = s.MintLink(row.connection, row.tenant, row.actor)
		}
		return shown
	}
	expires := found.ExpiresAt
	shown.State, shown.Expires = StateSignedIn, &expires
	if !s.cfg.Now().Before(expires.Add(-Margin)) {
		shown.State = StateExpiring
	}
	shown.Mismatch = tokens.Redirect != "" && tokens.Redirect != s.RedirectAddress()
	return shown
}

// Keep stores a refresh token the owner was given outside the flow, sealed, for the tenant and actor of a
// connection, so the first call renews an access token from it.
func (s *Service) Keep(connection, tenant, actor, refresh string) error {
	if _, ok := s.signIn(connection); !ok || refresh == "" {
		return fmt.Errorf("connection %s has no person sign-in, or no refresh token was given", connection)
	}
	row := s.rowOf(connection, tenant, actor)
	sealed, err := s.sealer.SealValue(held{Refresh: refresh}, row.bound())
	if err != nil {
		return err
	}
	declared, _ := s.signIn(connection)
	return s.cfg.Store.SaveSignIn(store.SignIn{
		Connection: row.connection, Tenant: row.tenant, Actor: row.actor, Sealed: sealed, Scopes: declared.Scopes,
		ExpiresAt: s.cfg.Now(), At: s.cfg.Now(),
	})
}
