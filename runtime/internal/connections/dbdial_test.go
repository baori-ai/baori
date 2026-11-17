package connections_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const (
	dbHost   = "db.internal.example"
	dbConn   = "orders"
	dbDriver = "postgres"
)

func databaseTable(host string) *connections.Table {
	return &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		dbConn:  {Driver: dbDriver, Hosts: []string{host}, Postgres: &connections.Postgres{Host: host, Port: 6432}},
		"store": {Driver: dbDriver},
		"shop":  {Driver: "http", Hosts: []string{"localhost"}},
		"sales": {Driver: "mysql", Hosts: []string{host}, MySQL: &connections.MySQL{Host: host, Port: 3306}},
	}}
}

type pipeDial struct{ dialed []string }

func (p *pipeDial) dial(_ context.Context, _, address string) (net.Conn, error) {
	p.dialed = append(p.dialed, address)
	near, far := net.Pipe()
	_ = far.Close()
	return near, nil
}

func TestAC50APostgresConnectionDialsItsDeclaredPrivateOrLocalHostAndPortOnly(t *testing.T) {
	cases := map[string]string{"private": "10.1.2.3", "this machine": "127.0.0.1", "public": "203.0.113.9"}
	for name, answer := range cases {
		dialer := &pipeDial{}
		fence := connections.Fence{Resolver: vendortest.NewResolver().Answer(dbHost, answer), Dial: dialer.dial}
		made, err := databaseTable(dbHost).DialDatabase(context.Background(), fence, dbConn, dbHost+":6432")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		_ = made.Close()
		if !slices.Equal(dialer.dialed, []string{net.JoinHostPort(answer, "6432")}) {
			t.Fatalf("%s: the fence dials the one checked address, got %v", name, dialer.dialed)
		}
	}
	literal := &pipeDial{}
	made, err := databaseTable("::1").DialDatabase(context.Background(), connections.Fence{Dial: literal.dial},
		dbConn, "[::1]:6432")
	if err != nil || !slices.Equal(literal.dialed, []string{"[::1]:6432"}) {
		t.Fatalf("a literal address is dialled as it is, got %v %v", literal.dialed, err)
	}
	_ = made.Close()
	door := databaseTable(dbHost).DoorOf(dbConn)
	if door.Scheme != dbDriver || !slices.Equal(door.Ports, []int{6432}) {
		t.Fatalf("a postgres connection's door is its one declared port, got %+v", door)
	}
}

func TestAC50AnUndeclaredPortHostOrConnectionIsRefusedBeforeAnyDial(t *testing.T) {
	refused := map[string][2]string{
		"an undeclared port":            {dbConn, dbHost + ":5432"},
		"a host outside the declared":   {dbConn, "other.example:6432"},
		"the store connection":          {"store", dbHost + ":6432"},
		"an address that is no address": {dbConn, "no-port"},
		"a port that is no number":      {dbConn, dbHost + ":pg"},
	}
	for name, asked := range refused {
		dialer := &pipeDial{}
		fence := connections.Fence{Resolver: vendortest.NewResolver().Answer(dbHost, "10.1.2.3"), Dial: dialer.dial}
		_, err := databaseTable(dbHost).DialDatabase(context.Background(), fence, asked[0], asked[1])
		if !errors.Is(err, connections.ErrFenced) || len(dialer.dialed) != 0 {
			t.Fatalf("%s is refused before any dial, got %v and %v", name, err, dialer.dialed)
		}
	}
	silent := connections.Fence{Resolver: vendortest.NewResolver(), Dial: (&pipeDial{}).dial}
	_, err := databaseTable(dbHost).DialDatabase(context.Background(), silent, dbConn, dbHost+":6432")
	if !errors.Is(err, connections.ErrFenced) {
		t.Fatalf("a host that does not resolve is refused, got %v", err)
	}
	failing := connections.Fence{
		Resolver: vendortest.NewResolver().Answer(dbHost, "10.1.2.3"),
		Dial:     func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("refused") },
	}
	_, err = databaseTable(dbHost).DialDatabase(context.Background(), failing, dbConn, dbHost+":6432")
	if !errors.Is(err, connections.ErrFenced) {
		t.Fatalf("a database that does not answer is a fenced failure, got %v", err)
	}
}

func TestAC50AnyOtherConnectionNamingLoopbackIsStillRefused(t *testing.T) {
	loopbackRefused(t, databaseTable(dbHost))
}

func loopbackRefused(t *testing.T, table *connections.Table) {
	t.Helper()
	dialer := &pipeDial{}
	fence := connections.Fence{Resolver: vendortest.NewResolver().Answer("localhost", "127.0.0.1"), Dial: dialer.dial}
	client := &http.Client{Transport: table.Network("shop", fence, 0)}
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://localhost/orders", nil)
	response, err := client.Do(request)
	if err == nil {
		_ = response.Body.Close()
	}
	if !errors.Is(err, connections.ErrFenced) || len(dialer.dialed) != 0 {
		t.Fatalf("an http connection naming loopback stays refused, got %v and %v", err, dialer.dialed)
	}
}

func TestAC49TheGuardLoadsAStorePostgresConnectionBesideOneWithStatements(t *testing.T) {
	file := t.TempDir() + "/connections.json"
	held := `{"format":1,"connections":{` +
		`"store":{"driver":"postgres","settings":{},"env":[{"setting":"url","key":"STORE_URL","fallback":false}]},` +
		`"orders":{"driver":"postgres","settings":{"host":"10.0.0.5","port":6432},` +
		`"env":[{"setting":"url","key":"ORDERS_URL","fallback":false}],"hosts":["10.0.0.5"],` +
		`"postgres":{"host":"10.0.0.5","port":6432}}}}`
	if err := os.WriteFile(file, []byte(held), 0o600); err != nil {
		t.Fatal(err)
	}
	table, err := connections.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if table.Connections["store"].Postgres != nil || table.Connections[dbConn].Postgres.Port != 6432 {
		t.Fatalf("the store connection stays a store and the statements one names its database, got %+v", table)
	}
}

func TestAC39AMySQLConnectionReachesItsDeclaredPrivateOrLocalHostAndPortWhileOthersRefuseLoopback(t *testing.T) {
	table := databaseTable(dbHost)
	for name, answer := range map[string]string{"private": "10.1.2.3", "this machine": mailLoopback} {
		dialer := &pipeDial{}
		fence := connections.Fence{Resolver: vendortest.NewResolver().Answer(dbHost, answer), Dial: dialer.dial}
		made, err := table.DialDatabase(context.Background(), fence, "sales", dbHost+":3306")
		if err != nil || !slices.Equal(dialer.dialed, []string{net.JoinHostPort(answer, "3306")}) {
			t.Fatalf("%s: a mysql connection reaches its declared host and port, got %v %v", name, dialer.dialed, err)
		}
		_ = made.Close()
		if _, err := table.DialDatabase(context.Background(), fence, "sales", dbHost+":3307"); !errors.Is(err,
			connections.ErrFenced) {
			t.Fatalf("%s: an undeclared port is refused, got %v", name, err)
		}
	}
	if door := table.DoorOf("sales"); door.Scheme != "mysql" || !slices.Equal(door.Ports, []int{3306}) {
		t.Fatalf("a mysql connection's door is its one declared port, got %+v", door)
	}
	loopbackRefused(t, table)
}
