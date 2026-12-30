package dataapi

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/consoletable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/gatetables"
	"github.com/baori-ai/baori/runtime/internal/store/tokens"
)

// Name is the driver name the Data API store's memory records declare, chosen in config/store.ts beside embedded and
// postgres.
const Name = "dataapi"

// Store is the Data API store, known by its connection name. It is the shared SQL store over the Data API transport.
type Store struct {
	*sqlstore.Store
	*tokens.SQL
	*consoletable.Table
	gatetables.Tables
	connection string
	wire       *transport
}

// Open opens the store on the Data API with the config the seam and secrets filled, migrates the schema forward over
// the reused Postgres dialect, and gives the store. The connection name, never the url or secret, is what a sentence
// shows.
func Open(ctx context.Context, connection string, cfg Config) (*Store, error) {
	connector := NewConnector(cfg)
	opened, err := openWith(ctx, connection, sql.OpenDB(connector))
	if err != nil {
		return nil, err
	}
	opened.wire = connector.transport
	return opened, nil
}

func openWith(ctx context.Context, connection string, db *sql.DB) (*Store, error) {
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("the store connection %s could not be opened: %w", connection, err)
	}
	opened, sqlTokens, err := postgres.Opened(ctx, db, connection)
	if err != nil {
		return nil, err
	}
	return &Store{
		Store: opened, SQL: sqlTokens, Table: postgres.Console(db), Tables: postgres.Gates(db), connection: connection,
	}, nil
}

// Connection is the connection name the store was opened under.
func (s *Store) Connection() string {
	return s.connection
}
