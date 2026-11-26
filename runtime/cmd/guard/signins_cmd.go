package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	guardclock "github.com/baori-ai/baori/runtime/cmd/guard/clock"
	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/signing"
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
	url        string
	keyEnv     string
}

// owner is who the CLI acts as when it withdraws a sign-in.
const owner = "owner"

// The verbs that page through who is signed in and count them, which need no key.
const (
	verbList   = "list"
	verbCounts = "counts"
)

// signInVerbs are the verbs `guard store sign-in` takes.
const (
	signInVerbs    = "link, state, states, list, counts, withdraw or keep"
	signInVerbList = "link state states list counts withdraw keep"
	verbKeep       = "keep"
)

// runSignIns runs one `guard store sign-in` verb on the project's store and prints one JSON line: a sign-in link, the
// state of each connection, a page of who is signed in, the counts Egret may read, a withdrawal, or a kept token.
func runSignIns(ctx context.Context, args []string, out io.Writer, env func(string) string) error {
	if len(args) == 0 {
		return fmt.Errorf("guard store sign-in: name a verb, %s", signInVerbs)
	}
	if !slices.Contains(strings.Split(signInVerbList, " "), args[0]) {
		return fmt.Errorf("guard store sign-in: %q is not a verb, use %s", args[0], signInVerbs)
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
	if held := new(*embedded.HeldError); errors.As(err, held) {
		return remoteSignIns(ctx, args[0], options, out, env)
	}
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
	flags.StringVar(&options.url, "url", "", "the running guard's address, when it holds the store")
	flags.StringVar(&options.keyEnv, "key-env", "", "the environment key holding an operator key for that guard")
	if err := flags.Parse(args); err != nil {
		return options, fmt.Errorf("guard store sign-in: %w, it takes --store, --store-config, --connections, "+
			"--console, --addr, --connection, --actor, --after, --limit, --token-env, --url and --key-env", err)
	}
	return options, nil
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
	case verbCounts:
		return signin.Counts(held, tenant)
	case verbList:
		return signin.List(held, options.asked(), tenant)
	}
	s, err := service()
	if err != nil {
		return nil, err
	}
	if verb == verbKeep {
		err := s.Keep(options.connection, tenant, signin.SubjectOf(options.actor), options.token)
		return map[string]bool{"kept": err == nil}, err
	}
	return s.Answer(ctx, verb, options.asked(), tenant, owner)
}

func (o signInOptions) asked() signin.Asked {
	return signin.Asked{Connection: o.connection, Actor: o.actor, After: o.after, Limit: o.limit}
}

// remoteSignIns runs a verb on the running guard that holds the store, through its owner's sign-in routes, with the
// key the --key-env variable holds, or the dev key a guard on fakes takes.
func remoteSignIns(
	ctx context.Context, verb string, options signInOptions, out io.Writer, env func(string) string,
) error {
	if verb == verbKeep {
		return errors.New("guard store sign-in keep: a running guard holds the store; stop it, then keep the token")
	}
	address := strings.TrimSuffix(options.url, "/") + signin.OwnerPrefix + verb
	if options.url == "" {
		address = "http://" + options.addr + signin.OwnerPrefix + verb
	}
	body, _ := json.Marshal(options.asked())
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, //nolint:gosec // the owner's own guard
		bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("guard store sign-in %s: %w", verb, err)
	}
	key := keys.DevKey
	if options.keyEnv != "" {
		key = env(options.keyEnv)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+key)
	answer, err := (&http.Client{Timeout: 30 * time.Second}).Do(request) //nolint:gosec // the owner's own guard
	if err != nil {
		return fmt.Errorf("guard store sign-in %s: a running guard holds the store and does not answer at %s; "+
			"give its address with --url", verb, address)
	}
	defer func() { _ = answer.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(answer.Body, 1<<20))
	if answer.StatusCode != http.StatusOK {
		said := struct {
			Error string `json:"error"`
		}{Error: "the guard answered " + answer.Status}
		_ = json.Unmarshal(data, &said)
		return fmt.Errorf("guard store sign-in %s: %s", verb, said.Error)
	}
	_, err = fmt.Fprintln(out, strings.TrimSpace(string(data)))
	return err
}

// signInFile is the compiled sign-in config, beside the entries file.
const signInFile = "signin.json"

// fetchLimit bounds what a key set or a token answer may be.
const fetchLimit = 1 << 20

// signedIn is the guard's trust in issuers: the verifier of user and client tokens, and the console sign-in.
type signedIn struct {
	verifier *callers.Verifier
	console  *console.Service
	gate     *stepup.Gate
}

// callersOf reads .baori/signin.json and builds one key set per issuer, each fetched only from its configured
// address through a fence that reaches that one host. A config that cannot be read trusts no issuer and says so.
func callersOf(s serving, sessions store.ConsoleSessions) signedIn {
	config, err := callers.Load(filepath.Join(filepath.Dir(s.options.entries), signInFile), s.env)
	if err != nil {
		s.logger.Warn("no issuer is trusted, as the sign-in config cannot be read: run baori build",
			slog.Any("error", err))
		return signedIn{}
	}
	if len(config.Issuers) == 0 {
		return signedIn{}
	}
	now := s.clockNow()
	sets := map[string]signing.KeyLookup{}
	for _, issuer := range config.Issuers {
		sets[issuer.Name] = signing.NewKeySet(fenceTo("sign-in-"+issuer.Name, issuer.JWKS), issuer.JWKS, now).Key
	}
	verifier := &callers.Verifier{
		Issuers: config.Issuers, Resource: strings.TrimRight(consoleOf(s.options), "/"),
		Keys: func(name string) signing.KeyLookup { return sets[name] },
	}
	trusted := signedIn{verifier: verifier}
	if config.Console != nil {
		network := fenceTo("sign-in-console", config.Console.Token)
		challenges, _ := framewire.Shared(keptStoreOf(s))
		wired, err := framewire.NewSignIn(framewire.SignInInputs{
			Console: *config.Console, Keys: sets[config.Console.Issuer.Name], Network: network, Env: s.env, Now: now,
			Logger: s.logger, Challenges: challenges,
		})
		if err != nil {
			s.logger.Warn("the console sign-in is off", slog.Any("error", err))
			return trusted
		}
		options := console.Options{
			Console: *config.Console, Verifier: verifier, Sessions: sessions, Public: consoleOf(s.options), Now: now,
			Random: rand.Reader, Network: network, Record: recordSignIn(s.logger),
		}
		wired.Wire(&options)
		trusted.console, trusted.gate = console.New(options), wired.Gate
		wired.Bind(trusted.console)
	}
	return trusted
}

// fenceTo is the fenced network of one sign-in address: only its host, on its scheme and port, never this machine
// or a private address, and an answer no larger than fetchLimit.
func fenceTo(name, address string) http.RoundTripper {
	parsed, err := url.Parse(address)
	if err != nil {
		parsed = &url.URL{Scheme: "https"}
	}
	server := connections.ServerOf(parsed, false)
	table := &connections.Table{Connections: map[string]connections.Connection{
		name: {Driver: "http", Hosts: []string{server.Host}},
	}}
	return table.Exact(name, connections.Fence{}, fetchLimit, server)
}

// clockNow is the time the guard reads: its clock, or the guard's own when none is set.
func (s serving) clockNow() func() time.Time {
	if s.clock != nil {
		return s.clock.Now
	}
	return guardclock.Guard().Now
}

// paneOriginOf is Egret's product origin the console sign-in names, or none when the console is not configured.
func paneOriginOf(signedIn *console.Service) string {
	if signedIn == nil {
		return ""
	}
	return signedIn.PaneOrigin()
}

// frontOf is the front door with the issuers it trusts, and the console sign-in beside it.
func frontOf(s serving, held store.Store, fetch door.Fetcher) (*door.Door, signedIn) {
	trusted, front := callersOf(s, held), doorOf(s, held, fetch)
	front.Callers = trusted.verifier
	return front, trusted
}

func doorOf(s serving, held store.Store, fetch door.Fetcher) *door.Door {
	live, public, limiter := s.options.mode == engine.ModeLive, consoleOf(s.options), door.NewStoredLimiter(held)
	return &door.Door{Keys: keys.NewStore(s.options.keys), Limiter: limiter, Live: live, Public: public, Fetch: fetch}
}

// extraOf builds what the guard serves for Egret and the live-update drivers, each off when its settings are not set.
func extraOf(
	s serving, held store.Store, hub *events.Hub, e *engine.Engine, in signedIn, calls *framewire.Peers,
	testEnv *framewire.TestEnv,
) (framewire.Wired, error) {
	_, spent := framewire.Shared(keptStoreOf(s))
	return framewire.Build(framewire.Inputs{
		Env: s.env, Now: s.clockNow(), Logger: s.logger, Store: held, Hub: hub, Answers: e,
		People: approvers.File{Path: s.options.approvers}, Gate: in.gate, Spent: spent, Fence: fenceTo, Peers: calls,
		TestEnv: testEnv,
	})
}

// peersHeld reads the calls between agents once, for both the outbound seam and the inbound route. A broken setting
// gives none here, so framewire.Build reads it again and stops the guard with its sentence.
func peersHeld(s serving) *framewire.Peers {
	held, err := framewire.NewPeers(framewire.Inputs{Env: s.env, Now: s.clockNow(), Logger: s.logger, Fence: fenceTo})
	if err != nil {
		return nil
	}
	return held
}

// keptStoreOf is the store the guard opened, before any wrapper, or none when it keeps nothing.
func keptStoreOf(s serving) store.Store {
	if s.kept == nil {
		return nil
	}
	return s.kept.Store
}

// recordSignIn logs each console sign-in event by kind, issuer and reason.
func recordSignIn(logger *slog.Logger) func(console.Event) {
	return func(e console.Event) {
		logger.Info("console sign-in", slog.String("kind", e.Kind), slog.String("issuer", e.Issuer),
			slog.String("reason", e.Reason))
	}
}
