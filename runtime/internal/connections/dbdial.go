package connections

import (
	"context"
	"fmt"
	"net"
	"strconv"
)

// schemePostgres is the door of a postgres connection with statements: the Postgres wire protocol to its one declared
// host and port.
const schemePostgres = "postgres"

// schemeMySQL is the door of a mysql connection: the MySQL client protocol to its one declared host and port.
const schemeMySQL = "mysql"

func postgresDoor(database *Postgres) Door {
	return Door{Scheme: schemePostgres, Ports: []int{database.Port}}
}

func mysqlDoor(database *MySQL) Door {
	return Door{Scheme: schemeMySQL, Ports: []int{database.Port}}
}

// database is the one database a postgres or mysql connection with statements reaches, or nil for any other.
func (c Connection) database() *Postgres {
	if c.MySQL != nil {
		return c.MySQL
	}
	return c.Postgres
}

// DialDatabase opens a fenced TCP connection from a postgres or mysql connection to the address its url or dsn names,
// which must be the one host and port the connection declares. The host is resolved once and the answered address
// dialled, so a lookup that changes after the check never reaches the dial. Unlike every other connection, the address
// may be public, private or this machine, since a database usually sits on a private network: the declared host and
// port are the bound. Nothing is sent on it yet; TLS, when the url or dsn asks for it, is the driver's.
func (t *Table) DialDatabase(ctx context.Context, fence Fence, connection, address string) (net.Conn, error) {
	database := t.Connections[connection].database()
	host, port, err := net.SplitHostPort(address)
	number, numberErr := strconv.Atoi(port)
	switch {
	case database == nil:
		return nil, fmt.Errorf("%w: connection %s is not a postgres or mysql connection with statements", ErrFenced,
			connection)
	case err != nil || numberErr != nil:
		return nil, fmt.Errorf("%w: connection %s: the address %s cannot be read", ErrFenced, connection, address)
	case host != database.Host || number != database.Port:
		return nil, fmt.Errorf("%w: connection %s may reach only %s on port %d, not %s", ErrFenced, connection,
			database.Host, database.Port, address)
	}
	found, err := fence.addresses(ctx, connection, host)
	if err != nil {
		return nil, err
	}
	var last error
	for _, one := range found {
		made, err := fence.dial(ctx, "tcp", net.JoinHostPort(one.Unmap().String(), port))
		if err == nil {
			return made, nil
		}
		last = err
	}
	return nil, fmt.Errorf("%w: connection %s: %s on port %d did not answer: %w", ErrFenced, connection, host,
		database.Port, last)
}
