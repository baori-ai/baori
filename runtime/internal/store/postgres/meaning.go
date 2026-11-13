package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

// ErrNoVector says why a Postgres store searches by words only.
var ErrNoVector = errors.New("the vector extension is not available on this server, so search by meaning is off; " +
	"install pgvector on the server, or keep searching by words")

// meaning turns on the vector extension and names its type and distance operator in the schema it lives in, so a
// store in any schema of the server reaches it.
func meaning() *sqlstore.Meaning {
	return &sqlstore.Meaning{Enable: func(ctx context.Context, db *sql.DB) (sqlstore.Vectors, error) {
		_, _ = db.ExecContext(ctx, `CREATE EXTENSION IF NOT EXISTS vector`)
		var schema string
		err := db.QueryRowContext(ctx, `SELECT n.nspname FROM pg_extension e
			JOIN pg_namespace n ON n.oid = e.extnamespace WHERE e.extname = 'vector'`).Scan(&schema)
		if err != nil {
			return sqlstore.Vectors{}, ErrNoVector
		}
		quoted := pgx.Identifier{schema}.Sanitize()
		return sqlstore.Vectors{Type: quoted + ".vector", Distance: "OPERATOR(" + quoted + ".<=>)"}, nil
	}}
}
