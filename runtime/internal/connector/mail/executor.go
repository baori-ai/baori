// Package mail calls the tools of a mail package connection live: send-mail over SMTP and search-mail and read-mail
// over IMAP, each on a connection the fence dialled to a declared host and port with TLS complete before any
// credential or message is sent. The protocol code is the standard library's net/smtp and a minimal IMAP client.
package mail

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/schema"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
)

// The settings a mail connection reads through env().
const (
	settingUsername = "username"
	settingPassword = "password"
)

// Executor runs the tools of mail connections. Now is the clock a composed message is dated by.
type Executor struct {
	Source connector.Source
	Tools  *connections.Tools
	Now    func() time.Time
}

type handler func(ctx context.Context, s *session, input map[string]any) (any, error)

// fieldFrom and fieldSubject are the sender and subject fields of a mail tool's input and answers.
const (
	fieldFrom    = "from"
	fieldSubject = "subject"
)

func handlers() map[string]handler {
	return map[string]handler{"send-mail": sendMail, "search-mail": searchMail, "read-mail": readMail}
}

// session is one tool call: its connection, its credentials, its policy and the secrets taken out of what it says.
type session struct {
	e          *Executor
	tool       connections.Tool
	grant      string
	connection string
	mail       connections.Mail
	username   string
	password   string
	policy     connections.Policy
	secrets    connector.Secrets
	hosted     *hostedSignIn
}

// Handles says whether a tool belongs to a mail connection, which this executor calls instead of the https one.
func (e *Executor) Handles(tool connections.Tool) bool {
	return e.Source.Table != nil && e.Source.Table.Connections[tool.Connection].Mail != nil
}

// Expresses says whether a mail tool is called live here, or gives its refusal sentence.
func (e *Executor) Expresses(tool connections.Tool) error {
	if !e.Handles(tool) {
		return fmt.Errorf("%w: connection %s is not a mail connection", connector.ErrNotExpressed, tool.Connection)
	}
	if _, ok := handlers()[e.nameOf(tool)]; !ok {
		return fmt.Errorf("%w: tool %s of connection %s is not a mail tool this guard knows", connector.ErrNotExpressed,
			e.nameOf(tool), tool.Connection)
	}
	return nil
}

func (e *Executor) nameOf(tool connections.Tool) string {
	if e.Tools != nil {
		for _, name := range slices.Sorted(maps.Keys(e.Tools.Tools)) {
			held := e.Tools.Tools[name]
			if held.Hash == tool.Hash && held.Connection == tool.Connection {
				return strings.TrimPrefix(name, tool.Connection+"/")
			}
		}
	}
	return tool.Name
}

func stated(err error) error {
	return &connector.Failure{Message: err.Error()}
}

// Run calls one mail tool for a step the engine has authorized and whose approval is bound. The credentials are read
// here and no earlier. A *connector.Failure is a stated failure; any other error leaves the outcome unknown, so a
// write parks. Every answer and error has the username and password taken out.
func (e *Executor) Run(ctx context.Context, tool connections.Tool, input any) (any, error) {
	if err := e.Expresses(tool); err != nil {
		return nil, stated(err)
	}
	s, err := e.open(ctx, tool)
	if err != nil {
		return nil, stated(err)
	}
	given, _ := input.(map[string]any)
	given = connections.Defaults(tool.Input, given)
	compiled, err := schema.Compile("", tool.Input)
	if err != nil || len(compiled.Validate(given)) > 0 {
		return nil, stated(fmt.Errorf("connection %s: tool %s was given an input its schema refuses", tool.Connection,
			s.grant))
	}
	started := e.now()
	output, err := handlers()[e.nameOf(tool)](ctx, s, given)
	s.report(started, err)
	if err != nil {
		return nil, s.clean(err)
	}
	return s.cleanOutput(output)
}

func (e *Executor) open(ctx context.Context, tool connections.Tool) (*session, error) {
	source := e.Source
	if source.Env == nil {
		source.Env = func(string) string { return "" }
	}
	connection := source.Table.Connections[tool.Connection]
	s := &session{
		e: e, tool: tool, connection: tool.Connection, mail: *connection.Mail,
		grant: tool.Connection + "/" + e.nameOf(tool), policy: source.Table.Policy(tool.Connection),
		secrets: connector.SecretsOf(source, tool.Connection),
	}
	for _, read := range connection.Env {
		value := source.Env(read.Key)
		switch read.Setting {
		case settingUsername:
			s.username = value
		case settingPassword:
			s.password = value
		}
	}
	if s.mail.Provider != "" {
		return s, s.signInOf(ctx, connection)
	}
	if s.username == "" || s.password == "" {
		return nil, fmt.Errorf("%w: connection %s needs its username and password in the guard's environment, "+
			"read through env() in config/connections.ts", connector.ErrNoKey, tool.Connection)
	}
	return s, nil
}

func (e *Executor) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (s *session) clean(err error) error {
	var failure *connector.Failure
	if errors.As(err, &failure) {
		return &connector.Failure{Message: s.secrets.Text(failure.Message), Untrusted: failure.Untrusted}
	}
	return errors.New(s.secrets.Text(err.Error()))
}

func (s *session) cleanOutput(output any) (any, error) {
	raw, _ := json.Marshal(output)
	var cleaned any
	_ = json.Unmarshal(s.secrets.JSON(raw), &cleaned)
	return cleaned, nil
}

func (s *session) report(started time.Time, err error) {
	logger := s.e.Source.Logger
	if logger == nil {
		return
	}
	outcome := "done"
	if err != nil {
		outcome = "failed"
	}
	logger.Info("live connector call", slog.String("connection", s.connection), slog.String("tool", s.grant),
		slog.String("transport", "mail"), slog.Duration("duration", s.e.now().Sub(started)),
		slog.String("outcome", outcome))
}

// dial opens a fenced connection to one endpoint, TLS complete before it returns: implicit TLS at once, or a
// STARTTLS upgrade the protocol makes in upgrade on the plain connection, which must be offered and must complete.
// With no upgrade the plain connection is returned for a client that upgrades it itself before it sends anything.
func (s *session) dial(ctx context.Context, endpoint connections.Endpoint, upgrade func(net.Conn) error) (
	net.Conn, error,
) {
	table, fence := s.e.Source.Table, s.e.Source.Fence
	if endpoint.TLS == connections.TLSImplicit {
		secured, err := table.DialTLS(ctx, fence, s.connection, endpoint)
		if err != nil {
			return nil, stated(err)
		}
		return secured, nil
	}
	plain, err := table.DialTCP(ctx, fence, s.connection, endpoint)
	if err != nil {
		return nil, stated(err)
	}
	if upgrade == nil {
		return plain, nil
	}
	if err := upgrade(plain); err != nil {
		_ = plain.Close()
		return nil, stated(fmt.Errorf("connection %s: %s on port %d refused, nothing was sent: %w", s.connection,
			endpoint.Host, endpoint.Port, err))
	}
	secured, err := table.Secure(ctx, fence, s.connection, plain, endpoint.Host)
	if err != nil {
		return nil, stated(err)
	}
	return secured, nil
}

// tlsConfig is the TLS a STARTTLS upgrade done by net/smtp uses: the fence's roots, the declared host and TLS 1.2, a
// vendor destination whose agreement is recorded.
func (s *session) tlsConfig(host string) *tls.Config {
	config := transit.Vendor(s.e.Source.Fence.Roots)
	config.ServerName = host
	return transit.Watch(config, transit.ClassVendor, s.e.Source.Fence.Agreements)
}

func (s *session) deadline(ctx context.Context, held net.Conn) {
	_ = held.SetDeadline(s.e.now().Add(s.policy.Attempt(ctx, s.e.now())))
}
