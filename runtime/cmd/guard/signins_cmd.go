package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/events"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

// signInOptions is what `guard store sign-in` was told: the store and connections serve reads, the console address
// sign-in links start at, and the connection, person and page a verb works on.
type signInOptions struct {
	serveOptions
	connection string
	actor      string
	after      string
	limit      int
	tokenEnv   string
	token      string
}

// owner is who the CLI acts as when it withdraws a sign-in.
const owner = "owner"

// The verb that pages through who is signed in, and the field naming the redirect address to register.
const (
	verbList      = "list"
	fieldRedirect = "redirect"
)

// signInVerbs are the verbs `guard store sign-in` takes.
const signInVerbs = "link, state, states, list, counts, withdraw or keep"

// runSignIns runs one `guard store sign-in` verb on the project's store and prints one JSON line: a sign-in link, the
// state of each connection, a page of who is signed in, the counts Egret may read, a withdrawal, or a kept token.
func runSignIns(ctx context.Context, args []string, out io.Writer, env func(string) string) error {
	if len(args) == 0 {
		return fmt.Errorf("guard store sign-in: name a verb, %s", signInVerbs)
	}
	options, err := parseSignIns(args[1:])
	if err != nil {
		return err
	}
	if options.tokenEnv != "" {
		options.token = env(options.tokenEnv)
	}
	table, err := connections.Load(options.connections)
	if err != nil {
		return fmt.Errorf("guard store sign-in: %w", err)
	}
	s := serving{options: options.serveOptions, env: env}
	opened, err := openStore(ctx, s, table)
	if err != nil {
		return fmt.Errorf("guard store sign-in: %w", err)
	}
	defer func() { _ = opened.Close() }()
	held, ok := opened.Store.(store.SignIns)
	if !ok {
		return errors.New("guard store sign-in: this store keeps no sign-ins; use the file store or Postgres")
	}
	answer, err := signInVerb(ctx, args[0], options, held, func() (*signin.Service, error) {
		return signInService(s, table, held)
	})
	if err != nil {
		return fmt.Errorf("guard store sign-in %s: %w", args[0], err)
	}
	data, _ := json.Marshal(answer)
	_, err = fmt.Fprintln(out, string(data))
	return err
}

func parseSignIns(args []string) (signInOptions, error) {
	var options signInOptions
	flags := flag.NewFlagSet("sign-in", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&options.store, "store", embedded.DefaultPath, "the store file")
	flags.StringVar(&options.storeConfig, "store-config", ".baori/store.json", "the compiled store choice")
	flags.StringVar(&options.connections, "connections", ".baori/connections.json", "the compiled connections")
	flags.StringVar(&options.console, "console", "", "the guard's public address")
	flags.StringVar(&options.addr, "addr", "127.0.0.1:4317", "the guard's address, when no console is given")
	flags.StringVar(&options.connection, "connection", "", "the connection")
	flags.StringVar(&options.actor, "actor", "", "whose sign-in, for a connection that belongs to the end user")
	flags.StringVar(&options.after, "after", "", "list the people after this one")
	flags.IntVar(&options.limit, "limit", 50, "list at most this many people")
	flags.StringVar(&options.tokenEnv, "token-env", "", "the environment key holding a refresh token to keep")
	if err := flags.Parse(args); err != nil {
		return options, fmt.Errorf("guard store sign-in: %w, it takes --store, --store-config, --connections, "+
			"--console, --addr, --connection, --actor, --after, --limit and --token-env", err)
	}
	options.actor, options.after = subjectOf(options.actor), subjectOf(options.after)
	return options, nil
}

// subjectOf gives the subject a person named on the command line is kept under, the same a run with that person's key
// carries.
func subjectOf(person string) string {
	return events.Actor{Kind: events.ActorKey, Name: person}.Subject()
}

func signInService(s serving, table *connections.Table, held store.SignIns) (*signin.Service, error) {
	root, err := memoryrules.LiveKey(s.env)
	if err != nil {
		return nil, err
	}
	return signin.New(signin.Config{
		Table: table, Store: held, Key: memoryrules.Derive(root).SignIn, Env: s.env, Public: consoleOf(s.options),
		Network: func(name string) http.RoundTripper { return table.Network(name, connections.Fence{}, 1<<20) },
	})
}

func signInVerb(
	ctx context.Context, verb string, options signInOptions, held store.SignIns,
	service func() (*signin.Service, error),
) (any, error) {
	tenant := memoryrules.DefaultTenant
	switch verb {
	case "counts":
		counts, err := held.CountSignIns(tenant)
		return map[string]any{"counts": counts}, err
	case verbList:
		return listSignIns(held, options, tenant)
	}
	s, err := service()
	if err != nil {
		return nil, err
	}
	switch verb {
	case "link":
		address, err := s.MintLink(options.connection, tenant, options.actor)
		return map[string]string{"address": address, fieldRedirect: s.RedirectAddress()}, err
	case "states":
		return statesOf(s, held, tenant)
	case "state":
		return s.StateOf(options.connection, tenant, options.actor), nil
	case "withdraw":
		return withdrawOf(ctx, s, options, tenant)
	case "keep":
		err := s.Keep(options.connection, tenant, options.actor, options.token)
		return map[string]bool{"kept": err == nil}, err
	}
	return nil, fmt.Errorf("%q is not a verb, use %s", verb, signInVerbs)
}

// person is one signed-in person on a page of the list: who, and in what state, never a token.
type person struct {
	Actor string `json:"actor"`
	State string `json:"state"`
}

func listSignIns(held store.SignIns, options signInOptions, tenant string) (any, error) {
	limit := min(max(options.limit, 1), 500)
	rows, err := held.ListSignIns(options.connection, tenant, options.after, limit)
	if err != nil {
		return nil, err
	}
	people := []person{}
	for _, row := range rows {
		state := signin.StateSignedIn
		if row.NeedsSignIn {
			state = signin.StateNeeds
		}
		people = append(people, person{Actor: events.SubjectName(row.Actor), State: state})
	}
	page := map[string]any{"people": people}
	if len(rows) == limit {
		page["next"] = events.SubjectName(rows[len(rows)-1].Actor)
	}
	return page, nil
}

func statesOf(s *signin.Service, held store.SignIns, tenant string) (any, error) {
	counts, err := held.CountSignIns(tenant)
	if err != nil {
		return nil, err
	}
	people := map[string]int{}
	for _, count := range counts {
		people[count.Connection] = count.People
	}
	return map[string]any{fieldRedirect: s.RedirectAddress(), "connections": s.States(tenant, people)}, nil
}

func withdrawOf(ctx context.Context, s *signin.Service, options signInOptions, tenant string) (any, error) {
	if options.actor == "" {
		count, err := s.WithdrawAll(ctx, options.connection, tenant, owner)
		return map[string]any{"withdrawn": count}, err
	}
	done, err := s.Withdraw(ctx, options.connection, tenant, options.actor, owner)
	if err != nil {
		return nil, err
	}
	return map[string]any{"withdrawn": done.Found, "actor": events.SubjectName(options.actor), "revoke": done.Revoke}, nil
}
