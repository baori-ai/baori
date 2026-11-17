// Package statements runs the statements of a postgres or mysql connection live: each tool is one statement the
// project declared, sent over pgx or the MySQL driver to the one host and port the connection names through the fence.
// A read runs in a READ ONLY transaction that is always rolled back; a write runs only after its bound approval, in
// its own transaction, and is never retried. Parameters are only ever bound, and the url or dsn, with its password, is
// in no answer, error or log line.
package statements

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

// settingURL is the setting a postgres connection reads its url from, through env() only.
const settingURL = "url"

// ErrMislabelled marks a statement marked read that writes: the database refused it inside the READ ONLY
// transaction with SQLSTATE 25006.
var ErrMislabelled = errors.New("a statement marked read writes")

// Executor runs the statements of postgres connections. Open makes the database handle over a parsed url; nil is pgx,
// and tests hold a server in memory behind the database/sql driver boundary instead.
type Executor struct {
	Source connector.Source
	Tools  *connections.Tools
	Open   func(config pgx.ConnConfig) *sql.DB
}

// nameOf is the statement's own name, found by the tool's hash among the compiled tools.
func nameOf(tools *connections.Tools, tool connections.Tool) string {
	if tools != nil {
		for grant, held := range tools.Tools {
			if held.Hash == tool.Hash && held.Connection == tool.Connection {
				return strings.TrimPrefix(grant, tool.Connection+"/")
			}
		}
	}
	return tool.Name
}

// Handles says whether a tool is a statement of a postgres connection, which this executor calls.
func (e *Executor) Handles(tool connections.Tool) bool {
	return tool.Statement != nil && e.Source.Table != nil &&
		e.Source.Table.Connections[tool.Connection].Postgres != nil
}

// Expresses says whether a statement is called live here, or gives its refusal sentence.
func (e *Executor) Expresses(tool connections.Tool) error {
	return expressed(e.Handles(tool), e.Tools, tool)
}

func expressed(handled bool, tools *connections.Tools, tool connections.Tool) error {
	if !handled {
		return fmt.Errorf("%w: connection %s has no statement %s", connector.ErrNotExpressed, tool.Connection,
			nameOf(tools, tool))
	}
	return nil
}

func stated(err error) error {
	return &connector.Failure{Message: err.Error(), Cause: err}
}

// Run calls one statement for a step the engine has authorized and whose approval is bound. The input is checked
// against the declared parameter types before anything is sent. A *connector.Failure is a stated failure, nothing
// written; any other error leaves a write's outcome unknown, so it parks. The url and its password are taken out of
// every answer and error.
func (e *Executor) Run(ctx context.Context, tool connections.Tool, input any) (any, error) {
	return runCall(ctx, e.Expresses(tool), tool, input, postgresDialect{}, e.open)
}

// runCall binds the input, opens the call's own database handle and runs the statement once, taking every secret out
// of what it says.
func runCall(ctx context.Context, refusal error, tool connections.Tool, input any, kind dialect,
	open func(connections.Tool) (*call, error),
) (any, error) {
	if refusal != nil {
		return nil, stated(refusal)
	}
	given, _ := input.(map[string]any)
	args, err := bind(tool, given, kind)
	if err != nil {
		return nil, stated(err)
	}
	c, err := open(tool)
	if err != nil {
		return nil, stated(err)
	}
	defer func() { _ = c.db.Close() }()
	output, err := c.run(ctx, args)
	c.report(err)
	if err != nil {
		return nil, c.clean(err)
	}
	return output, nil
}

// prepared is a call with no database yet and the secret setting it reads, its value and its env key, or the refusal
// sentence when the guard's environment does not hold it.
func prepared(source connector.Source, tools *connections.Tools, tool connections.Tool, kind dialect,
	setting string,
) (*call, string, string, error) {
	if source.Env == nil {
		source.Env = func(string) string { return "" }
	}
	c := &call{
		tool: tool, name: nameOf(tools, tool), statement: *tool.Statement, logger: source.Logger,
		secrets: connector.SecretsOf(source, tool.Connection), dialect: kind,
	}
	value, key := "", ""
	for _, read := range source.Table.Connections[tool.Connection].Env {
		if read.Setting == setting {
			value, key = source.Env(read.Key), read.Key
		}
	}
	if value == "" {
		return nil, "", "", fmt.Errorf("%w: connection %s needs its %s in the guard's environment, read through env() "+
			"in config/connections.ts", connector.ErrNoKey, tool.Connection, setting)
	}
	return c, value, key, nil
}

func (e *Executor) open(tool connections.Tool) (*call, error) {
	c, address, key, err := prepared(e.Source, e.Tools, tool, postgresDialect{}, settingURL)
	if err != nil {
		return nil, err
	}
	config, err := parsed(address, tool.Connection, c.logger)
	if err != nil {
		return nil, err
	}
	if config.Password != "" {
		c.secrets[key+" password"] = config.Password
	}
	fenced(config, e.Source, tool.Connection)
	opener := e.Open
	if opener == nil {
		opener = func(config pgx.ConnConfig) *sql.DB { return stdlib.OpenDB(config) }
	}
	c.db = opener(*config)
	c.db.SetMaxOpenConns(1)
	return c, nil
}

// parsed reads a connection's url with the store's TLS rule and refuses the simple query mode the same way the store
// does, logging the refusal by setting name, never the url.
func parsed(address, connection string, logger *slog.Logger) (*pgx.ConnConfig, error) {
	config, err := pgx.ParseConfig(postgres.Verified(address))
	if err != nil {
		return nil, fmt.Errorf("connection %s has a url this guard cannot read; check it in the environment", connection)
	}
	if err := postgres.Extended(config, "connection "+connection); err != nil {
		if logger != nil {
			logger.Warn("postgres url refused", slog.String("connection", connection),
				slog.String("setting", postgres.QueryModeSetting))
		}
		return nil, err
	}
	return config, nil
}

// fenced makes every connection the driver opens go through the fence to the declared host and port: no lookup of
// its own, no fallback address and the fence's certificate roots when the url asks for TLS.
func fenced(config *pgx.ConnConfig, source connector.Source, connection string) {
	config.Fallbacks = nil
	config.LookupFunc = func(_ context.Context, host string) ([]string, error) { return []string{host}, nil }
	config.DialFunc = func(ctx context.Context, _, address string) (net.Conn, error) {
		return source.Table.DialDatabase(ctx, source.Fence, connection, address)
	}
	if config.TLSConfig != nil && source.Fence.Roots != nil {
		config.TLSConfig.RootCAs = source.Fence.Roots
	}
}

func (c *call) report(err error) {
	if c.logger == nil {
		return
	}
	outcome := "done"
	if err != nil {
		outcome = "failed"
	}
	c.logger.Info("live connector call", slog.String("connection", c.tool.Connection),
		slog.String("tool", c.tool.Connection+"/"+c.name), slog.String("transport", c.dialect.transport()),
		slog.String("outcome", outcome))
}

func (c *call) clean(err error) error {
	var failure *connector.Failure
	if errors.As(err, &failure) {
		return &connector.Failure{
			Message: c.secrets.Text(failure.Message), Untrusted: failure.Untrusted,
			Cause: failure.Cause,
		}
	}
	return errors.New(c.secrets.Text(err.Error()))
}
