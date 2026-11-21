// Package gatetables gives a SQL store the two tables the guard's gates keep in the run database: the step-up
// challenges and the email approval links already used. A store embeds Tables, so every replica on one database
// redeems a challenge and spends a link once.
package gatetables

import (
	"database/sql"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/linktable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/stepuptable"
)

// Tables holds the gates' tables over one database.
type Tables struct {
	challenges *stepuptable.Table
	links      *linktable.Table
}

// New gives the gates' tables over a database, with its placeholder rewriter and the type its times are kept as.
func New(db *sql.DB, q func(string) string, nanos string) Tables {
	return Tables{
		challenges: stepuptable.New(stepuptable.Dialect{DB: db, Q: q, Nanos: nanos}),
		links:      linktable.New(linktable.Dialect{DB: db, Q: q, Nanos: nanos}),
	}
}

// Challenges is the step-up gate's challenge store.
func (t Tables) Challenges() *stepuptable.Table {
	return t.challenges
}

// UsedLinks is the store of email approval links already used.
func (t Tables) UsedLinks() *linktable.Table {
	return t.links
}
