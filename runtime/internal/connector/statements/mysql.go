package statements

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"time"

	gomysql "github.com/go-sql-driver/mysql"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
)

// settingDSN is the setting a mysql connection reads its dsn from, through env() only.
const settingDSN = "dsn"

// ErrDSNRefused marks a dsn that asks for values written into the query text, a network other than tcp, or TLS that
// skips or may fall back from checking the certificate.
var ErrDSNRefused = errors.New("the dsn asks for something this guard refuses")

// MySQL runs the statements of mysql connections. Open makes the database handle over a parsed dsn; nil is the MySQL
// driver, and tests hold a server in memory behind the database/sql driver boundary instead.
type MySQL struct {
	Source connector.Source
	Tools  *connections.Tools
	Open   func(config *gomysql.Config) (*sql.DB, error)
}

// Handles says whether a tool is a statement of a mysql connection, which this executor calls.
func (m *MySQL) Handles(tool connections.Tool) bool {
	return tool.Statement != nil && m.Source.Table != nil &&
		m.Source.Table.Connections[tool.Connection].MySQL != nil
}

// Expresses says whether a statement is called live here, or gives its refusal sentence.
func (m *MySQL) Expresses(tool connections.Tool) error {
	return expressed(m.Handles(tool), m.Tools, tool)
}

// Run calls one statement as the postgres executor does: the input checked before anything is sent, each value bound
// to its ? by a server-side prepared statement, and the dsn and its password taken out of every answer and error.
func (m *MySQL) Run(ctx context.Context, tool connections.Tool, input any) (any, error) {
	return runCall(ctx, m.Expresses(tool), tool, input, mysqlDialect{}, m.open)
}

func (m *MySQL) open(tool connections.Tool) (*call, error) {
	c, dsn, key, err := prepared(m.Source, m.Tools, tool, mysqlDialect{}, settingDSN)
	if err != nil {
		return nil, err
	}
	config, err := mysqlConfig(dsn, tool.Connection, c.logger)
	if err != nil {
		return nil, err
	}
	if config.Passwd != "" {
		c.secrets[key+" password"] = config.Passwd
	}
	mysqlFenced(config, m.Source, tool.Connection)
	opener := m.Open
	if opener == nil {
		opener = openMySQL
	}
	c.db, err = opener(config)
	if err != nil {
		return nil, fmt.Errorf("connection %s has a dsn this guard cannot use; check it in the environment",
			tool.Connection)
	}
	c.db.SetMaxOpenConns(1)
	return c, nil
}

func openMySQL(config *gomysql.Config) (*sql.DB, error) {
	made, err := gomysql.NewConnector(config)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(made), nil
}

// quiet is the driver's logger: the driver logs nothing of a call, so no line can carry the dsn.
type quiet struct{}

func (quiet) Print(...any) {}

// mysqlConfig reads a connection's dsn and holds it to the guard's rules: TCP only, TLS verified when asked for and
// never skipped or preferred, values always bound, never interpolated, no LOAD DATA LOCAL files, one statement per
// call, times read in UTC and no read or write timeout of the driver's own that could stop a statement before its
// limit. A refusal names the setting, never the dsn.
func mysqlConfig(dsn, connection string, logger *slog.Logger) (*gomysql.Config, error) {
	config, err := gomysql.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("connection %s has a dsn this guard cannot read; check it in the environment",
			connection)
	}
	refused := ""
	switch {
	case config.InterpolateParams:
		refused = "interpolateParams"
	case config.Net != "tcp":
		refused = "the network " + config.Net
	case config.TLSConfig != "" && config.TLSConfig != "true" && config.TLSConfig != "false":
		refused = "tls=" + config.TLSConfig
	}
	if refused != "" {
		if logger != nil {
			logger.Warn("mysql dsn refused", slog.String("connection", connection), slog.String("setting", refused))
		}
		return nil, fmt.Errorf("%w: connection %s sets %s, which this guard refuses; use tcp, tls=true or no tls, and "+
			"leave interpolateParams out, so values are sent bound and certificates are checked", ErrDSNRefused,
			connection, refused)
	}
	config.AllowAllFiles = false
	config.MultiStatements = false
	config.InterpolateParams = false
	config.AllowFallbackToPlaintext = false
	config.AllowCleartextPasswords = false
	config.AllowOldPasswords = false
	config.ParseTime = true
	config.Loc = time.UTC
	config.ReadTimeout, config.WriteTimeout = 0, 0
	config.Logger = quiet{}
	return config, nil
}

// mysqlFenced makes every connection the driver opens go through the fence to the declared host and port, with the
// fence's certificate roots when the dsn asks for TLS, a vendor destination whose agreement is recorded.
func mysqlFenced(config *gomysql.Config, source connector.Source, connection string) {
	config.DialFunc = func(ctx context.Context, _, address string) (net.Conn, error) {
		return source.Table.DialDatabase(ctx, source.Fence, connection, address)
	}
	if config.TLS != nil {
		config.TLS.MinVersion = tls.VersionTLS12
		if source.Fence.Roots != nil {
			config.TLS.RootCAs = source.Fence.Roots
		}
		config.TLS = transit.Watch(config.TLS, transit.ClassVendor, source.Fence.Agreements)
	}
}
