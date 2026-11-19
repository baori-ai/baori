package dataapi

import (
	"context"
	"database/sql/driver"
	"io"
)

// ExecContext runs a write through the Data API, carrying the open transaction id when one is open.
func (c *conn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	out, err := c.transport.execute(ctx, c.tx, named(query), args)
	if err != nil {
		return nil, err
	}
	return result{updated: out.NumberOfRecordsUpdated}, nil
}

// QueryContext runs a read through the Data API and gives its rows, carrying the open transaction id when one is open.
func (c *conn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	out, err := c.transport.execute(ctx, c.tx, named(query), args)
	if err != nil {
		return nil, err
	}
	return newRows(out), nil
}

// executeResult is what an Execute answers: the column names, the rows, and the count a write changed.
type executeResult struct {
	ColumnMetadata         []columnMeta `json:"columnMetadata"`
	Records                [][]field    `json:"records"`
	NumberOfRecordsUpdated int64        `json:"numberOfRecordsUpdated"`
}

type columnMeta struct {
	Name string `json:"name"`
}

type result struct{ updated int64 }

func (result) LastInsertId() (int64, error) { return 0, errNoLastID }

func (r result) RowsAffected() (int64, error) { return r.updated, nil }

// rows reads an Execute answer one record at a time, each cell mapped back to a Go value.
type rows struct {
	columns []string
	records [][]field
	at      int
}

func newRows(out executeResult) *rows {
	columns := make([]string, len(out.ColumnMetadata))
	for at, column := range out.ColumnMetadata {
		columns[at] = column.Name
	}
	return &rows{columns: columns, records: out.Records}
}

func (r *rows) Columns() []string { return r.columns }

func (*rows) Close() error { return nil }

func (r *rows) Next(dest []driver.Value) error {
	if r.at >= len(r.records) {
		return io.EOF
	}
	row := r.records[r.at]
	r.at++
	for at := range dest {
		if at < len(row) {
			dest[at] = fromField(row[at])
		}
	}
	return nil
}
