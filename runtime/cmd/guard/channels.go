package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	guardclock "github.com/baori-ai/baori/runtime/cmd/guard/clock"
	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/channels/teams"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The channel drivers this guard holds, by the driver of a connection, the settings a Teams connection reads its
// tenant and client secret through, the tenant its fake plays when none is set, and the size of the fake signing
// secret.
const (
	driverSlack    = "slack"
	driverTeams    = "teams"
	tenantSetting  = "tenant"
	secretSetting  = "clientSecret"
	fakeTenant     = "00000000-0000-0000-0000-000000000000"
	fakeSecretSize = 32
)

// channelsOf builds the approval channels: one driver for each connection on a driver with a channel driver and a
// signing to verify its answers by. On fakes each is the channel's fake, and presses are signed with a secret made for
// this process; live, each is the client that reaches the connection's own hosts with its own key.
func channelsOf(s serving, table *connections.Table, st store.Store) *channels.Service {
	clock := s.clock
	if clock == nil {
		clock = guardclock.Guard()
	}
	drivers, signings := map[string]channels.Driver{}, map[string]channels.Signing{}
	for name, connection := range heldTable(table).Connections {
		if connection.Signing == nil {
			continue
		}
		driver, keys, err := channelDriver(s, table, name, clock.Now)
		if err != nil {
			s.logger.Error("an approval channel could not start", slog.String("connection", name), slog.Any("error", err))
		}
		if driver == nil {
			continue
		}
		drivers[name] = driver
		signings[name] = channels.Signing{Scheme: connection.Signing.Scheme, Secret: connection.Signing.Secret, Keys: keys}
	}
	fakeSecret := ""
	if s.options.Mode == engine.ModeFakes {
		fakeSecret = freshSecret()
	}
	return channels.New(channels.Options{
		Store: st, Drivers: drivers, Console: consoleOf(s.options), Clock: clock, Logger: s.logger,
		Signings: signings, Env: s.env, FakeSecret: fakeSecret,
	})
}

// mailsOf puts approval emails beside the card channels, sent with the guard's own mail tools, never through the
// router of the built-in tools.
func mailsOf(
	s serving, cards *channels.Service, table *connections.Table, tools *connections.Tools, live engine.Connector,
) engine.Channels {
	if router, routed := live.(phasehwire.Router); routed {
		live = router.Live
	}
	return framewire.ApprovalMail(cards, framewire.Letters{
		Connector: live, Connections: table, Tools: tools, People: approvers.File{Path: s.options.Approvers},
		Env: envOf(s), Now: s.clockNow(), Runtime: consoleOf(s.options), Logger: s.logger,
	})
}

// channelDriver is the driver of a connection's approval channel and, for Teams, the published keys its answers are
// checked against; none for a connection on any other driver.
func channelDriver(s serving, table *connections.Table, name string, now func() time.Time) (
	channels.Driver, signing.TeamsKeys, error,
) {
	switch table.Connections[name].Driver {
	case driverSlack:
		return slackDriver(s, table, name), nil, nil
	case driverTeams:
		return teamsDriver(s, table, name, now)
	default:
		return nil, nil, nil
	}
}

func slackDriver(s serving, table *connections.Table, name string) channels.Driver {
	if s.options.Mode != engine.ModeLive {
		return slack.NewFake()
	}
	key := tokenKey(table.Connections[name])
	return slack.NewClient(slack.ClientOptions{
		Transport: table.Transport(name, http.DefaultTransport), Token: func() string { return s.env(key) },
	})
}

// teamsDriver is the Teams client of a connection, whose calls, key fetches and reply addresses all pass its fence,
// or on fakes the Teams fake, whose presses are signed under a key made for this process.
func teamsDriver(s serving, table *connections.Table, name string, now func() time.Time) (
	channels.Driver, signing.TeamsKeys, error,
) {
	connection := table.Connections[name]
	tenant := s.env(envKeyOf(connection, tenantSetting))
	reach := func(host string) error { return table.ReachHTTP(name, host) }
	if s.options.Mode != engine.ModeLive {
		if tenant == "" {
			tenant = fakeTenant
		}
		fake, err := teams.NewFake(teams.FakeOptions{Tenant: tenant, Reach: reach})
		if err != nil {
			return nil, nil, err
		}
		return fake, fake.Keys, nil
	}
	fenced := table.Transport(name, http.DefaultTransport)
	appKey, passwordKey := connection.Signing.Secret, envKeyOf(connection, secretSetting)
	client := teams.NewClient(teams.ClientOptions{
		Transport: fenced, AppID: func() string { return s.env(appKey) },
		Password: func() string { return s.env(passwordKey) }, Tenant: tenant, Reach: reach, Now: now,
	})
	return client, teams.NewKeySet(fenced, "", now).Key, nil
}

// envKeyOf is the env key a connection's setting reads, empty when it reads none.
func envKeyOf(connection connections.Connection, setting string) string {
	for _, read := range connection.Env {
		if read.Setting == setting {
			return read.Key
		}
	}
	return ""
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
	if options.Console != "" {
		return options.Console
	}
	addr := strings.TrimPrefix(options.Addr, "http://")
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
	host, _, err := net.SplitHostPort(strings.TrimPrefix(options.Addr, "http://"))
	_, port, got := net.SplitHostPort(listener.Addr().String())
	if err != nil || got != nil {
		return options
	}
	options.Addr = net.JoinHostPort(host, port)
	return options
}

// setEntries routes from a table, and on a live guard with no --console says once which hubspot-v3 or twilio routes
// are signed over the listening address, which a delivery sent to a public address never matches.
func setEntries(routes *entries.Source, table *entries.Table, s serving) {
	routes.Set(table)
	if s.options.Mode != engine.ModeLive || s.options.Console != "" {
		return
	}
	var named []string
	for _, route := range table.Routes {
		public := route.Signing != nil &&
			(route.Signing.Scheme == signing.SchemeHubSpot || route.Signing.Scheme == signing.SchemeTwilio)
		if public && !slices.Contains(named, route.Address) {
			named = append(named, route.Address)
		}
	}
	if len(named) > 0 {
		s.logger.Warn("a hubspot-v3 or twilio route is signed over the listening address, as no --console is set: "+
			"set --console to the public address the deliveries are sent to", slog.String("routes", strings.Join(named, ", ")))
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
	key, err := signInKey(s)
	if !durable || err != nil {
		return nil
	}
	clock := s.clock
	if clock == nil {
		clock = guardclock.Guard()
	}
	service, err := signin.New(signin.Config{
		Table: table, Store: held, Key: key, Env: s.env, Public: consoleOf(s.options),
		Network: func(name string) http.RoundTripper { return table.Network(name, connections.Fence{}, 1<<20) },
		Now:     clock.Now, Fakes: s.options.Mode == engine.ModeFakes, Record: func(e signin.Event) {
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
// signInKey is the key the hosted sign-in seals its tokens with, derived from the sign-in root. A root that cannot be
// read gives its error beside the derivation's refusal of no key.
func signInKey(s serving) ([]byte, error) {
	root, err := signInRoot(s)
	keys, derived := memoryrules.Derive(root)
	return keys.SignIn, errors.Join(err, derived)
}

func signInRoot(s serving) ([]byte, error) {
	switch {
	case s.options.Mode == engine.ModeFakes && s.env(memoryrules.KeyEnv) == "":
		return hex.DecodeString(freshSecret())
	case s.options.Mode == engine.ModeFakes, s.options.Mode == engine.ModeLive:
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

func checkAddr(options serveOptions) error {
	if options.AllowRemote || isLoopback(options.Addr) {
		return nil
	}
	return fmt.Errorf(
		"guard serve: %s is not a loopback address, use 127.0.0.1 or pass --allow-remote to listen beyond this machine",
		options.Addr)
}

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}

// refuseOpenRemote refuses --allow-remote while an open route is held, since a proxy makes outside callers look local.
func refuseOpenRemote(s serving, routes *entries.Source) error {
	if s.options.AllowRemote && routes.Table().Open() {
		return errors.New("guard serve: --allow-remote is refused while entries.json holds an open route, " +
			"since a proxy on this machine makes outside callers look local; remove .public() and build again")
	}
	return nil
}

// paneOriginOf is Egret's product origin the console sign-in names, or none when the console is not configured.
func paneOriginOf(signedIn *console.Service) string {
	if signedIn == nil {
		return ""
	}
	return signedIn.PaneOrigin()
}
