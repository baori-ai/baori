package statements

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	gomysql "github.com/go-sql-driver/mysql"
)

// MySQL error numbers the guard reads: a write inside START TRANSACTION READ ONLY, and a SELECT stopped by
// MAX_EXECUTION_TIME.
const (
	mysqlReadOnly = 1792
	mysqlTimedOut = 3024
)

// The declared types whose MySQL values the guard reads or binds in a way of their own.
const (
	kindBoolean  = "boolean"
	kindBigint   = "bigint"
	kindInteger  = "integer"
	kindBit      = "bit"
	kindBinary   = "binary"
	kindDatetime = "datetime"
	kindJSON     = "json"
	kindDate     = "date"
)

// mysqlDialect opens a statement's transaction with session limits on the call's own connection, which is closed
// after the call, so they never carry over. MAX_EXECUTION_TIME bounds a SELECT on the server; any other statement is
// bounded by the call's deadline, and a write waits for a row lock no longer than its limit, in whole seconds.
type mysqlDialect struct{}

func (mysqlDialect) transport() string { return "mysql" }

func (mysqlDialect) opening(write bool, millis int64) []string {
	mode := "START TRANSACTION READ ONLY"
	if write {
		mode = "START TRANSACTION READ WRITE"
	}
	return []string{
		"SET SESSION time_zone = '+00:00'",
		fmt.Sprintf("SET SESSION max_execution_time = %d", millis),
		fmt.Sprintf("SET SESSION innodb_lock_wait_timeout = %d", (millis+999)/1000),
		mode,
	}
}

func (mysqlDialect) database(err error) (refusal, bool) {
	var database *gomysql.MySQLError
	if !errors.As(err, &database) {
		return refusal{}, false
	}
	return refusal{
		code: string(database.SQLState[:]), message: database.Message,
		readOnly: database.Number == mysqlReadOnly, timedOut: database.Number == mysqlTimedOut,
	}, true
}

// decode is a MySQL column value as JSON holds it: DECIMAL as its exact text, DATETIME and TIMESTAMP in RFC 3339 in
// UTC, BIT as a number, or as true or false when declared boolean, binary as base64 and JSON as the value it holds.
func (mysqlDialect) decode(kind string, value any) any {
	switch held := value.(type) {
	case time.Time:
		if kind == kindDate {
			return held.Format(time.DateOnly)
		}
		return held.UTC().Format(time.RFC3339Nano)
	case int64:
		if kind == kindBoolean {
			return held != 0
		}
	case []byte:
		if read, ok := byteReaders()[kind]; ok {
			if value, ok := read(held); ok {
				return value
			}
		}
		return string(held)
	}
	return value
}

func bits(held []byte) uint64 {
	var number uint64
	for _, one := range held {
		number = number<<8 | uint64(one)
	}
	return number
}

func parsedInt(held []byte) (any, bool) {
	number, err := strconv.ParseInt(string(held), 10, 64)
	return number, err == nil
}

// byteReaders read a column the driver gives as bytes by its declared type; a type with none, or bytes it cannot
// read, is answered as its text.
func byteReaders() map[string]func([]byte) (any, bool) {
	return map[string]func([]byte) (any, bool){
		kindBinary:  func(held []byte) (any, bool) { return base64.StdEncoding.EncodeToString(held), true },
		kindBit:     func(held []byte) (any, bool) { return bits(held), true },
		kindBoolean: func(held []byte) (any, bool) { return bits(held) != 0, true },
		kindInteger: parsedInt,
		kindBigint:  parsedInt,
		kindJSON: func(held []byte) (any, bool) {
			var decoded any
			return decoded, json.Unmarshal(held, &decoded) == nil
		},
		"double": func(held []byte) (any, bool) {
			number, err := strconv.ParseFloat(string(held), 64)
			return number, err == nil
		},
	}
}

// bound is a parameter as the driver sends it: a whole number as an integer, binary decoded from base64, a datetime
// as a time in UTC and JSON as its text. A value that cannot be read so is refused before anything is sent.
func (mysqlDialect) bound(kind string, value any) (any, bool) {
	if kind == kindJSON {
		encoded, _ := json.Marshal(value)
		return string(encoded), true
	}
	switch held := value.(type) {
	case float64:
		return boundNumber(kind, held), true
	case string:
		return boundText(kind, held)
	}
	return value, true
}

func boundNumber(kind string, number float64) any {
	switch kind {
	case kindInteger, kindBigint:
		return int64(number)
	case kindBit:
		return uint64(number)
	}
	return number
}

func boundText(kind, text string) (any, bool) {
	switch kind {
	case kindBinary:
		decoded, err := base64.StdEncoding.DecodeString(text)
		return decoded, err == nil
	case kindDatetime:
		at, err := time.Parse(time.RFC3339Nano, text)
		return at.UTC(), err == nil
	}
	return text, true
}
