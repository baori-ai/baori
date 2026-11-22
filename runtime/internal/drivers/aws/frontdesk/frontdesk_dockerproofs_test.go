//go:build dockerproofs

package frontdesk_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	awsdesk "github.com/baori-ai/baori/runtime/internal/drivers/aws/frontdesk"
	deskconformance "github.com/baori-ai/baori/runtime/internal/store/conformance/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// emulatorKey names the layer 2 emulator's address, set once docker/compose.aws.yaml is up.
const emulatorKey = "BAORI_TEST_AWS_EMULATOR"

// emulatorClient opens the client on the layer 2 emulator, failing when it is not up.
func emulatorClient(t *testing.T) awsdesk.Client {
	t.Helper()
	endpoint := os.Getenv(emulatorKey)
	if endpoint == "" {
		t.Fatal(emulatorKey + " is not set; bring up docker/compose.aws.yaml to run this proof")
	}
	return awsdesk.Client{Call: &call.Client{
		Settings: aws.Settings{Region: "us-east-1", Endpoint: endpoint}, Host: awsdesk.Service,
		Service: awsdesk.Service, Credentials: func(string) string { return "test" },
	}}
}

// freshTable creates a desk table of its own on the emulator, with its time to live on ttl_at.
func freshTable(t *testing.T, client awsdesk.Client) string {
	t.Helper()
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	table := "baori-desk-" + hex.EncodeToString(suffix)
	if _, err := client.CreateTable(context.Background(), table, map[string]string{"baori:managed": "true"}); err != nil {
		t.Fatalf("creating the desk table: %v", err)
	}
	if name, err := client.TTL(context.Background(), table); err != nil || name != awsdesk.AttrTTL {
		t.Fatalf("the table's time to live is %q %v", name, err)
	}
	return table
}

// @obligation AC-12
// @obligation AC-64
func TestDynamoFrontDeskConformanceOnTheEmulator(t *testing.T) {
	client := emulatorClient(t)
	deskconformance.Run(t, deskconformance.Harness{Fresh: func(t *testing.T, now func() time.Time) frontdesk.Desk {
		t.Helper()
		return &awsdesk.Desk{Client: client, Table: freshTable(t, client), Now: now}
	}})
}

// The two tenants that write the same kind and name on one table.
const (
	acme   = "acme"
	globex = "globex"
)

// @obligation AC-11
// TestExpiredButUnsweptItemsAreAbsent writes items whose ttl_at lies years ahead of the emulator's wall clock, so its
// sweep cannot remove them, then moves the desk's clock past their ends: the rows are still in the table, yet Get reads
// nothing, an only-if-absent put writes and an increment starts again, so the sweep lag never shows an expired item.
func TestExpiredButUnsweptItemsAreAbsent(t *testing.T) {
	client := emulatorClient(t)
	table := freshTable(t, client)
	written := time.Now().UTC().AddDate(5, 0, 0)
	ends := written.Add(time.Minute)
	clock := written
	d := &awsdesk.Desk{Client: client, Table: table, Now: func() time.Time { return clock }}
	card := frontdesk.Key{Tenant: acme, Kind: frontdesk.StatusCard, Name: "run-1"}
	counter := frontdesk.Key{Tenant: acme, Kind: frontdesk.RateLimit, Name: "window"}
	put(t, d, frontdesk.Put{Item: frontdesk.Item{Key: card, Value: []byte(`"old"`), ExpiresAt: ends}})
	counted(t, d, counter, 5, ends, 5)
	clock = ends
	if _, found, err := d.Get(context.Background(), card); err != nil || found {
		t.Fatalf("an expired card reads found=%v %v, want absent", found, err)
	}
	before := &awsdesk.Desk{Client: client, Table: table, Now: func() time.Time { return written }}
	if _, found, err := before.Get(context.Background(), card); err != nil || !found {
		t.Fatalf("the expired row was swept already (found=%v %v), so the proof shows nothing", found, err)
	}
	later := ends.Add(time.Minute)
	put(t, d, frontdesk.Put{OnlyIfAbsent: true, Item: frontdesk.Item{Key: card, Value: []byte(`"new"`), ExpiresAt: later}})
	counted(t, d, counter, 1, later, 1)
}

// put writes one item, which must be written.
func put(t *testing.T, d *awsdesk.Desk, p frontdesk.Put) {
	t.Helper()
	if outcome, err := d.Put(context.Background(), p); err != nil || outcome != frontdesk.Written {
		t.Fatalf("writing %s %s gave %s %v, want written", p.Item.Key.Tenant, p.Item.Key.Kind, outcome, err)
	}
}

// counted adds by to a count, which must then read want.
func counted(t *testing.T, d *awsdesk.Desk, key frontdesk.Key, by int64, ends time.Time, want int64) {
	t.Helper()
	if count, err := d.Increment(context.Background(), key, by, ends); err != nil || count != want {
		t.Fatalf("counting for %s gave %d %v, want %d", key.Tenant, count, err, want)
	}
}

// @obligation AC-13
// TestTenantsNeverMeetOnTheDynamoDesk has two tenants write items of the same kind and name on one emulator table:
// each reads only its own item, and an increment counts only its own.
func TestTenantsNeverMeetOnTheDynamoDesk(t *testing.T) {
	client := emulatorClient(t)
	now := time.Now().UTC()
	d := &awsdesk.Desk{Client: client, Table: freshTable(t, client), Now: func() time.Time { return now }}
	ends := now.Add(time.Hour)
	for _, kind := range []frontdesk.Kind{frontdesk.StatusCard, frontdesk.WakeClaim, frontdesk.WebhookDedup} {
		for _, tenant := range []string{acme, globex} {
			value := []byte(`"` + tenant + `"`)
			key := frontdesk.Key{Tenant: tenant, Kind: kind, Name: string(kind)}
			put(t, d, frontdesk.Put{OnlyIfAbsent: true, Item: frontdesk.Item{Key: key, Value: value, ExpiresAt: ends}})
		}
		for _, tenant := range []string{acme, globex} {
			held, found, err := d.Get(context.Background(), frontdesk.Key{Tenant: tenant, Kind: kind, Name: string(kind)})
			if err != nil || !found || string(held.Value) != `"`+tenant+`"` {
				t.Errorf("%s reads the %s %s (found=%v %v), want its own", tenant, kind, held.Value, found, err)
			}
		}
	}
	for _, tenant := range []string{acme, globex} {
		counted(t, d, frontdesk.Key{Tenant: tenant, Kind: frontdesk.RateLimit, Name: "window"}, 1, ends, 1)
	}
}
