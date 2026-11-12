package main

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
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
