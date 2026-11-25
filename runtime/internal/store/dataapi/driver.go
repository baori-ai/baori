// Package dataapi is the store on an Aurora Postgres cluster reached through the RDS Data API. It is a hand-rolled
// database/sql driver over Signature Version 4 HTTP and JSON, reusing runtime/internal/sigv4 and adding no AWS SDK.
// Aurora Postgres is the engine underneath, so the store runs the shared sqlstore migrations and the Postgres dialect
// unchanged; only the transport differs. The driver rewrites the dialect's $N placeholders into Data API :pN named
// parameters, maps Go values to and from the Data API typed fields, and retries the DatabaseResumingException.
package dataapi

import (
	"context"
	"database/sql/driver"
	"errors"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// Service is the Signature Version 4 signing name of the RDS Data API.
const Service = "rds-data"

// The environment keys the driver reads its credentials from at each request, so a rotated session token is picked up.
const (
	keyAccess = "AWS_ACCESS_KEY_ID"
	keySecret = "AWS_SECRET_ACCESS_KEY" //nolint:gosec // the name of an environment key, not a credential
	keyToken  = "AWS_SESSION_TOKEN"     //nolint:gosec // the name of an environment key, not a credential
)

const requestTimeout = 60 * time.Second

var (
	errNoDSN     = errors.New("the Data API store opens only through its connector, not a url")
	errNoPrepare = errors.New("the Data API store runs statements directly, not through a prepared statement")
	errNoLastID  = errors.New("the Data API store has no last insert id; Postgres returns generated keys with RETURNING")
)

// Config is what the driver signs and sends with: the endpoint the seam resolved, the region, the Aurora cluster and
// secret ARNs, the database name every sentence names, the credentials reader and, for tests, the client and clock.
type Config struct {
	Endpoint    string
	Region      string
	ResourceARN string
	SecretARN   string
	Database    string
	Env         func(string) string
	Client      *http.Client
	Clock       scheduler.Clock
	// ResumeBudget is how long a statement is retried while the cluster resumes from an auto-pause;
	// DefaultResumeBudget when zero.
	ResumeBudget time.Duration
}

// DefaultResumeBudget is the resume budget of a connection that sets none. Real Aurora Serverless v2 resumes took
// 15.9, 18.7, 19.8 and 32.7 s on the first statement (docs/drivers/aws.md, A2), the last close to the earlier 35 s.
const DefaultResumeBudget = 60 * time.Second

// Connector opens connections on the Data API with one shared configuration and transport.
type Connector struct {
	transport *transport
}

// NewConnector fills the client, clock and credentials reader with their defaults and gives a connector over it.
func NewConnector(cfg Config) *Connector {
	if cfg.Env == nil {
		cfg.Env = func(string) string { return "" }
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: requestTimeout}
	}
	if cfg.Clock == nil {
		cfg.Clock = scheduler.SystemClock{}
	}
	if cfg.ResumeBudget <= 0 {
		cfg.ResumeBudget = DefaultResumeBudget
	}
	return &Connector{transport: &transport{cfg: cfg}}
}

// Connect gives one connection on the shared transport.
func (c *Connector) Connect(context.Context) (driver.Conn, error) {
	return &conn{transport: c.transport}, nil
}

// Driver gives the driver behind the connector; it opens nothing from a url, since the store uses the connector.
func (c *Connector) Driver() driver.Driver { return apiDriver{} }

type apiDriver struct{}

func (apiDriver) Open(string) (driver.Conn, error) { return nil, errNoDSN }

// conn is one Data API connection: the shared transport and, while a transaction is open, its id carried on every call.
type conn struct {
	transport *transport
	tx        string
}

func (c *conn) Prepare(string) (driver.Stmt, error) { return nil, errNoPrepare }

func (c *conn) Close() error { return nil }

func (c *conn) Begin() (driver.Tx, error) { return c.BeginTx(context.Background(), driver.TxOptions{}) }

// BeginTx opens a Data API transaction and carries its id on every statement until the transaction ends.
func (c *conn) BeginTx(ctx context.Context, _ driver.TxOptions) (driver.Tx, error) {
	id, err := c.transport.begin(ctx)
	if err != nil {
		return nil, err
	}
	c.tx = id
	return &txn{conn: c}, nil
}

// Ping runs a trivial statement so opening the store surfaces an unreachable cluster, as the Postgres store pings.
func (c *conn) Ping(ctx context.Context) error {
	_, err := c.transport.execute(ctx, "", "SELECT 1", nil)
	return err
}

type txn struct{ conn *conn }

func (t *txn) Commit() error {
	err := t.conn.transport.commit(context.Background(), t.conn.tx)
	t.conn.tx = ""
	return err
}

func (t *txn) Rollback() error {
	err := t.conn.transport.rollback(context.Background(), t.conn.tx)
	t.conn.tx = ""
	return err
}
