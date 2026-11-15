package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The channel drivers this guard holds, by the driver of a connection, and the size of the fake signing secret.
const (
	driverSlack    = "slack"
	fakeSecretSize = 32
)

// channelsOf builds the approval channels: one driver for each connection on a driver with a channel driver and a
// signing to verify its answers by. On fakes each is the channel's fake, and presses are signed with a secret made for
// this process; live, each is the client that reaches the connection's own hosts with its own key.
func channelsOf(s serving, table *connections.Table, st store.Store) *channels.Service {
	drivers, signings := map[string]channels.Driver{}, map[string]channels.Signing{}
	for name, connection := range heldTable(table).Connections {
		if connection.Driver != driverSlack || connection.Signing == nil {
			continue
		}
		drivers[name] = slackDriver(s, table, name)
		signings[name] = channels.Signing{Scheme: connection.Signing.Scheme, Secret: connection.Signing.Secret}
	}
	fakeSecret := ""
	if s.options.mode == engine.ModeFakes {
		fakeSecret = freshSecret()
	}
	clock := s.clock
	if clock == nil {
		clock = guardClock()
	}
	return channels.New(channels.Options{
		Store: st, Drivers: drivers, Console: consoleOf(s.options), Clock: clock, Logger: s.logger,
		Signings: signings, Env: s.env, FakeSecret: fakeSecret,
	})
}

func slackDriver(s serving, table *connections.Table, name string) channels.Driver {
	if s.options.mode != engine.ModeLive {
		return slack.NewFake()
	}
	key := tokenKey(table.Connections[name])
	return slack.NewClient(slack.ClientOptions{
		Transport: table.Transport(name, http.DefaultTransport), Token: func() string { return s.env(key) },
	})
}

// tokenKey is the env key of a connection's bot token: the one its key or token setting reads.
func tokenKey(connection connections.Connection) string {
	for _, read := range connection.Env {
		if read.Setting == "key" || read.Setting == "token" {
			return read.Key
		}
	}
	return ""
}

// consoleOf is the console address a card links to: --console, else the listening address, with localhost for a
// host left empty or unspecified, since no browser opens http://:8080.
func consoleOf(options serveOptions) string {
	if options.console != "" {
		return options.console
	}
	addr := strings.TrimPrefix(options.addr, "http://")
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if host == "" || net.ParseIP(host).IsUnspecified() {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// bound is the options with the port the listener holds, so a free port asked for as :0 reads as the port it got
// and a signed webhook address or a sign-in back address names a port that answers. The host stays as given.
func bound(options serveOptions, listener net.Listener) serveOptions {
	host, _, err := net.SplitHostPort(strings.TrimPrefix(options.addr, "http://"))
	_, port, got := net.SplitHostPort(listener.Addr().String())
	if err != nil || got != nil {
		return options
	}
	options.addr = net.JoinHostPort(host, port)
	return options
}

// setEntries routes from a table, and on a live guard with no --console says once which hubspot-v3 routes are
// signed over the listening address, which a delivery sent to a public address never matches.
func setEntries(routes *entries.Source, table *entries.Table, s serving) {
	routes.Set(table)
	if s.options.mode != engine.ModeLive || s.options.console != "" {
		return
	}
	var named []string
	for _, route := range table.Routes {
		hubSpot := route.Signing != nil && route.Signing.Scheme == signing.SchemeHubSpot
		if hubSpot && !slices.Contains(named, route.Address) {
			named = append(named, route.Address)
		}
	}
	if len(named) > 0 {
		s.logger.Warn("a hubspot-v3 route is signed over the listening address, as no --console is set: set --console "+
			"to the public address the deliveries are sent to", slog.String("routes", strings.Join(named, ", ")))
	}
}

func freshSecret() string {
	buffer := make([]byte, fakeSecretSize)
	_, _ = rand.Read(buffer)
	return hex.EncodeToString(buffer)
}

func heldTable(table *connections.Table) *connections.Table {
	if table == nil {
		return &connections.Table{}
	}
	return table
}

// signInsOf is the guard's hosted sign-in, made once per durable store. Live needs the memory key set, since the
// tokens it keeps are sealed with a key derived from it and must outlive a restart; on fakes a sign-in holds no token,
// so a key made for this guard does. The redirect address comes from the console address alone.
func signInsOf(s serving, table *connections.Table) *signin.Service {
	if s.kept == nil || s.kept.signIns != nil {
		return s.keptSignIns()
	}
	held, durable := s.kept.Store.(store.SignIns)
	root, err := signInRoot(s)
	if !durable || err != nil {
		return nil
	}
	clock := s.clock
	if clock == nil {
		clock = guardClock()
	}
	service, err := signin.New(signin.Config{
		Table: table, Store: held, Key: memoryrules.Derive(root).SignIn, Env: s.env, Public: consoleOf(s.options),
		Network: func(name string) http.RoundTripper { return table.Network(name, connections.Fence{}, 1<<20) },
		Now:     clock.Now, Fakes: s.options.mode == engine.ModeFakes, Record: func(e signin.Event) {
			s.logger.Info("connection sign-in", slog.String("kind", e.Kind), slog.String("connection", e.Connection),
				slog.String("who", e.Who), slog.String("whose", e.Whose), slog.String("reason", e.Reason))
		},
	})
	if err == nil {
		service.Prune(context.Background(), memoryrules.DefaultTenant, owner)
		s.kept.signIns = service
	}
	return service
}

// signInRoot is the key the sign-ins are sealed under: the memory key live, and on fakes a fresh one when none is set.
func signInRoot(s serving) ([]byte, error) {
	switch {
	case s.options.mode == engine.ModeFakes && s.env(memoryrules.KeyEnv) == "":
		return hex.DecodeString(freshSecret())
	case s.options.mode == engine.ModeFakes, s.options.mode == engine.ModeLive:
		return memoryrules.LiveKey(s.env)
	}
	return nil, errors.New("no sign-in in this mode")
}

func (s serving) keptSignIns() *signin.Service {
	if s.kept == nil {
		return nil
	}
	return s.kept.signIns
}

// signInRoutes are the sign-in pages and owner's routes of the guard's hosted sign-in, none when it has none.
func signInRoutes(s serving, table *connections.Table) server.SignIns {
	if service := signInsOf(s, table); service != nil {
		return service
	}
	return nil
}
