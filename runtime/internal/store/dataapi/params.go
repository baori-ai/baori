package dataapi

import (
	"database/sql/driver"
	"regexp"
	"strconv"
)

// placeholder matches the $N placeholders the Postgres dialect emits, so the driver can rewrite them for the Data API.
var placeholder = regexp.MustCompile(`\$(\d+)`)

// named rewrites the dialect's $1, $2 placeholders into the Data API's :p1, :p2 named parameters.
func named(query string) string {
	return placeholder.ReplaceAllString(query, ":p$1")
}

// parameter is one named value the Data API binds into a statement.
type parameter struct {
	Name  string `json:"name"`
	Value field  `json:"value"`
}

// parameters builds the named parameters in ordinal order, so :pN binds the Nth argument with no gaps or off-by-one.
func parameters(args []driver.NamedValue) ([]parameter, error) {
	params := make([]parameter, 0, len(args))
	for _, arg := range args {
		value, err := toField(arg.Value)
		if err != nil {
			return nil, err
		}
		params = append(params, parameter{Name: "p" + strconv.Itoa(arg.Ordinal), Value: value})
	}
	return params, nil
}
