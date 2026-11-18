package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/url"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
)

// freshSchema gives the server's url on a schema of its own, dropped when the test ends.
func freshSchema(t *testing.T, address string) string {
	t.Helper()
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	name := "baori_wake_" + hex.EncodeToString(random)
	db, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("opening the server: %v", err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(context.Background(), `CREATE SCHEMA `+name); err != nil {
		t.Fatalf("creating a schema: %v", err)
	}
	t.Cleanup(func() {
		if again, err := sql.Open("pgx", address); err == nil {
			_, _ = again.ExecContext(context.Background(), `DROP SCHEMA `+name+` CASCADE`)
			_ = again.Close()
		}
	})
	parsed, _ := url.Parse(address)
	query := parsed.Query()
	query.Set("search_path", name)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func TestAC90TwoGuardWakesForOneRouteAndTimeStartOneRun(t *testing.T) {
	address := freshSchema(t, conformance.PostgresURL(t))
	g := newWakeGuard(t, map[string]string{nudgedAgent: nudgedPlan}, routesOf(scheduleRoute(nudgedAgent)))
	writeFile(t, ".baori/store.json", `{"store":1,"connection":"db"}`)
	writeFile(t, ".baori/connections.json", postgresConnections)
	g.env = postgresEnv(address, hex.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	g.kept(func(store.Store) {})
	g.clock.Set(slotAt(10))
	outcomes, failures := make([]string, 2), make([]error, 2)
	var both sync.WaitGroup
	for i := range outcomes {
		both.Go(func() {
			outcomes[i], failures[i] = handleWake(context.Background(), g.serving(), g.routeWake(nudgedAgent, slotAt(10)))
		})
	}
	both.Wait()
	got := fmt.Sprint(outcomes)
	if (got != "[started duplicate]" && got != "[duplicate started]") || failures[0] != nil || failures[1] != nil {
		t.Fatalf("two guard wakes gave %s (%v), want one started and one duplicate", got, failures)
	}
	var runs []store.Run
	var err error
	g.kept(func(held store.Store) { runs, err = held.Runs(store.RunWaiting) })
	if err != nil || len(runs) != 1 {
		t.Errorf("got %d runs (%v), want the one run started", len(runs), err)
	}
}
