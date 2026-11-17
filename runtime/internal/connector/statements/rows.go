package statements

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

// bind checks an input against the statement's declared parameter types and gives the values bound in order, as $1,
// $2 and on or as each ?, before anything is sent. A value of the wrong type is refused here, so it never reaches the
// database.
func bind(tool connections.Tool, given map[string]any, kind dialect) ([]any, error) {
	given = connections.Defaults(tool.Input, given)
	compiled, err := schema.Compile("", tool.Input)
	refused := fmt.Errorf("connection %s: the statement was given an input its parameter types refuse, so nothing "+
		"was sent", tool.Connection)
	if err != nil || len(compiled.Validate(given)) > 0 {
		return nil, refused
	}
	args := make([]any, 0, len(tool.Statement.Params))
	for _, param := range tool.Statement.Params {
		value, ok := kind.bound(param.Type, given[param.Name])
		if !ok {
			return nil, refused
		}
		args = append(args, value)
	}
	return args, nil
}

func boundValue(kind string, value any) any {
	number, isNumber := value.(float64)
	switch {
	case isNumber && (kind == kindInteger || kind == kindBigint):
		return int64(number)
	case kind == "jsonb":
		encoded, _ := json.Marshal(value)
		return string(encoded)
	}
	return value
}

// collect reads a result whole or refuses it whole: a column the statement does not declare, one row past maxRows or
// one byte past maxBytes, measured on the decoded rows as they stream in, stops the read and nothing is answered.
func (c *call) collect(ctx context.Context, rows *sql.Rows) ([]map[string]any, error) {
	defer func() { _ = rows.Close() }()
	names, err := rows.Columns()
	if err != nil {
		return nil, c.refused(ctx, err)
	}
	for _, name := range names {
		if _, ok := c.statement.Columns[name]; !ok {
			return nil, stated(fmt.Errorf("connection %s: the statement %s returned the column %s, which it does "+
				"not declare, so the result was refused. Declare the column with its data class", c.tool.Connection,
				c.name, name))
		}
	}
	found := []map[string]any{}
	var size int64
	for rows.Next() {
		row, err := c.row(rows, names)
		if err != nil {
			return nil, c.refused(ctx, err)
		}
		encoded, _ := json.Marshal(row)
		size += int64(len(encoded))
		if len(found) == c.statement.MaxRows || size > c.statement.MaxBytes {
			return nil, c.overLimit()
		}
		found = append(found, row)
	}
	if err := rows.Err(); err != nil {
		return nil, c.refused(ctx, err)
	}
	return found, nil
}

func (c *call) overLimit() error {
	return stated(fmt.Errorf("connection %s: the statement %s returned more than its limit of %d rows or %d bytes, "+
		"so the whole result was refused and no row was answered. Narrow the statement or raise its limit",
		c.tool.Connection, c.name, c.statement.MaxRows, c.statement.MaxBytes))
}

func (c *call) row(rows *sql.Rows, names []string) (map[string]any, error) {
	values := make([]any, len(names))
	pointers := make([]any, len(names))
	for at := range values {
		pointers[at] = &values[at]
	}
	if err := rows.Scan(pointers...); err != nil {
		return nil, err
	}
	row := make(map[string]any, len(names))
	for at, name := range names {
		row[name] = c.dialect.decode(c.statement.Columns[name], values[at])
	}
	return row, nil
}

// decoded is a column value as JSON holds it: a date as YYYY-MM-DD, a time in RFC 3339, numeric as a number, jsonb
// as the value it holds.
func decoded(kind string, value any) any {
	switch held := value.(type) {
	case time.Time:
		if kind == "date" {
			return held.Format(time.DateOnly)
		}
		return held.UTC().Format(time.RFC3339Nano)
	case []byte:
		return decoded(kind, string(held))
	case string:
		return decodedText(kind, held)
	}
	return value
}

func decodedText(kind, text string) any {
	switch kind {
	case "jsonb":
		var held any
		if json.Unmarshal([]byte(text), &held) == nil {
			return held
		}
	case "numeric":
		if number, err := strconv.ParseFloat(text, 64); err == nil {
			return number
		}
	}
	return text
}
