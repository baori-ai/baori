package main

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// signInFile is the compiled sign-in config, beside the entries file.
const signInFile = "signin.json"

// fetchLimit bounds what a key set or a token answer may be.
const fetchLimit = 1 << 20

// signedIn is the guard's trust in issuers: the verifier of user and client tokens, and the console sign-in.
type signedIn struct {
	verifier *callers.Verifier
	console  *console.Service
}

// callersOf reads .baori/signin.json and builds one key set per issuer, each fetched only from its configured
// address through a fence that reaches that one host. A config that cannot be read trusts no issuer and says so.
func callersOf(s serving) signedIn {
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
		trusted.console = console.New(console.Options{
			Console: *config.Console, Verifier: verifier, Public: consoleOf(s.options), Now: now, Random: rand.Reader,
			Network: fenceTo("sign-in-console", config.Console.Token), Record: func(e console.Event) {
				s.logger.Info("console sign-in", slog.String("kind", e.Kind), slog.String("issuer", e.Issuer),
					slog.String("reason", e.Reason))
			},
		})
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
	return guardClock().Now
}
