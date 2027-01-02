package signin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/jsonanswer"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// OwnerPrefix is where the guard serves the owner's sign-in commands, behind its key check.
const OwnerPrefix = "/api/sign-in/"

// OwnerRefused is the sentence a caller without full access reads on an owner's sign-in command.
const OwnerRefused = "the owner's sign-in commands need the dev key in fakes mode or a key holding operator"

// OwnerVerbs are the owner's sign-in commands the guard serves while it holds the store.
const OwnerVerbs = "link, state, states, list, counts or withdraw"

// Asked is one owner's sign-in command: the connection, and the person by the name of their key, never a token.
type Asked struct {
	Connection string `json:"connection"`
	Actor      string `json:"actor"`
	After      string `json:"after"`
	Limit      int    `json:"limit"`
}

// SubjectOf gives the subject a person named by their key is kept under, the same a run with that key carries.
func SubjectOf(person string) string {
	return events.Actor{Kind: events.ActorKey, Name: person}.Subject()
}

// verbState reads one sign-in's state.
const verbState = "state"

// errAsked marks an owner's command that names nothing it can work on.
var errAsked = errors.New("the sign-in command does not fit")

// Person is one signed-in person on a page of the list: who, and in what state, never a token.
type Person struct {
	Actor string `json:"actor"`
	State string `json:"state"`
}

// List gives a page of who is signed in on a connection, by name, after the person named, with the next name when
// there may be more.
func List(held store.SignIns, asked Asked, tenant string) (map[string]any, error) {
	limit := min(max(asked.Limit, 1), 500)
	if asked.Limit == 0 {
		limit = 50
	}
	rows, err := held.ListSignIns(asked.Connection, tenant, SubjectOf(asked.After), limit)
	if err != nil {
		return nil, err
	}
	people := []Person{}
	for _, row := range rows {
		state := StateSignedIn
		if row.NeedsSignIn {
			state = StateNeeds
		}
		people = append(people, Person{Actor: events.SubjectName(row.Actor), State: state})
	}
	page := map[string]any{"people": people}
	if len(rows) == limit {
		page["next"] = events.SubjectName(rows[len(rows)-1].Actor)
	}
	return page, nil
}

// Counts gives the count of people signed in per connection of a tenant, the one thing Egret may read. A person who
// withdrew, or whose renewal was refused, is not counted.
func Counts(held store.SignIns, tenant string) (map[string]any, error) {
	counts, err := held.CountSignIns(tenant)
	return map[string]any{"counts": counts}, err
}

// Answer runs one owner's sign-in command for a tenant: who is the caller a withdrawal is recorded under.
func (s *Service) Answer(ctx context.Context, verb string, asked Asked, tenant, who string) (any, error) {
	actor := SubjectOf(asked.Actor)
	switch verb {
	case "counts":
		return Counts(s.cfg.Store, tenant)
	case "list":
		return List(s.cfg.Store, asked, tenant)
	case "link":
		address, err := s.MintLink(asked.Connection, tenant, actor)
		return map[string]string{"address": address, "redirect": s.RedirectAddress()}, err
	case "states":
		return s.statesOf(tenant)
	case verbState:
		if _, ok := s.signIn(asked.Connection); !ok {
			return nil, &NoSignIn{Connection: asked.Connection}
		}
		if s.EndUser(asked.Connection) && actor == "" {
			return nil, noPerson(asked.Connection)
		}
		return s.StateOf(asked.Connection, tenant, actor), nil
	case "withdraw":
		return s.withdrawOf(ctx, asked, tenant, who)
	}
	return nil, fmt.Errorf("%w: %q is not a sign-in command, use %s", errAsked, verb, OwnerVerbs)
}

func (s *Service) statesOf(tenant string) (any, error) {
	counts, err := s.cfg.Store.CountSignIns(tenant)
	if err != nil {
		return nil, err
	}
	people := map[string]int{}
	for _, count := range counts {
		people[count.Connection] = count.People
	}
	return map[string]any{"redirect": s.RedirectAddress(), "connections": s.States(tenant, people)}, nil
}

func (s *Service) withdrawOf(ctx context.Context, asked Asked, tenant, who string) (any, error) {
	if asked.Actor == "" {
		count, err := s.WithdrawAll(ctx, asked.Connection, tenant, who)
		return map[string]any{"withdrawn": count}, err
	}
	done, err := s.Withdraw(ctx, asked.Connection, tenant, SubjectOf(asked.Actor), who)
	if err != nil {
		return nil, err
	}
	return map[string]any{"withdrawn": done.Found, "actor": asked.Actor, "revoke": done.Revoke}, nil
}

// Caller names who sent a request and says whether that caller has full access.
type Caller func(r *http.Request) (who string, full bool)

// Owner serves the owner's sign-in commands at POST /api/sign-in/{verb} for callers with full access, so the CLI can
// reach a guard that holds the store. No answer carries a token.
func (s *Service) Owner(caller Caller) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+OwnerPrefix+"{verb}", func(w http.ResponseWriter, r *http.Request) {
		who, full := caller(r)
		if !full {
			jsonanswer.Write(w, http.StatusForbidden, jsonanswer.Sentence(OwnerRefused))
			return
		}
		var asked Asked
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
		if err != nil || json.Unmarshal(data, &asked) != nil {
			jsonanswer.Write(w, http.StatusBadRequest, jsonanswer.Sentence("the request is not a connection and a person"))
			return
		}
		answer, err := s.Answer(context.WithoutCancel(r.Context()), r.PathValue("verb"), asked, s.cfg.Tenant, who)
		jsonanswer.Answer(w, answer, err, ownerStatus)
	})
	return mux
}

func ownerStatus(err error) int {
	switch {
	case errors.Is(err, errAsked):
		return http.StatusNotFound
	case errors.Is(err, ErrNeedsSignIn), errors.As(err, new(*NoSignIn)):
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}
