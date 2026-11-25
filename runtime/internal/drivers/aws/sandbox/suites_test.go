//go:build awssandbox

package sandbox_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	awsdesk "github.com/baori-ai/baori/runtime/internal/drivers/aws/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	deskconformance "github.com/baori-ai/baori/runtime/internal/store/conformance/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// The shared suites on real AWS. drivertest.Run is not among them: its Setup counts every change the driver makes and
// every output it sends through seams a real deploy does not have, so it stays on the layer 1 fake and the emulator.

func randomSuffix(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 4)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(raw)
}

// sandboxTable makes a desk table of its own, waits until it is ACTIVE (CreateTable does), and deletes it when the
// test ends, even when it failed, so a failed night leaves no billable table.
func (s sandbox) sandboxTable(t *testing.T, client awsdesk.Client) string {
	t.Helper()
	table := "baori-sandbox-desk-" + randomSuffix(t)
	t.Cleanup(func() {
		err := client.Call.JSON(context.Background(), "1.0", "DynamoDB_20120810.DeleteTable",
			map[string]string{"TableName": table}, nil)
		if err != nil {
			t.Errorf("deleting the table %s: %v", table, err)
		}
	})
	if _, err := client.CreateTable(t.Context(), table, map[string]string{sandboxTag: nightly}); err != nil {
		t.Fatalf("creating the table %s: %v", table, err)
	}
	return table
}

// TestSandboxFrontDeskConformance runs the front desk conformance suite on real DynamoDB, a table per test.
func TestSandboxFrontDeskConformance(t *testing.T) {
	s := configured(t)
	client := awsdesk.Client{Call: s.client(awsdesk.Service)}
	deskconformance.Run(t, deskconformance.Harness{Fresh: func(t *testing.T, now func() time.Time) frontdesk.Desk {
		t.Helper()
		return &awsdesk.Desk{Client: client, Table: s.sandboxTable(t, client), Now: now}
	}})
}

// dataAPI is the Data API store configuration on the sandbox cluster, its endpoint derived from the region as the
// guard derives it.
func (s sandbox) dataAPI(database string) dataapi.Config {
	return dataapi.Config{
		Endpoint: aws.From(os.Getenv, s.region).EndpointFor(dataapi.Service), Region: s.region,
		ResourceARN: os.Getenv(keyCluster), SecretARN: os.Getenv(keySecret), Database: database, Env: os.Getenv,
	}
}

// sandboxDatabase makes a database of its own through execute-statement on the postgres database and drops it when
// the test ends, even when it failed; each statement runs on its own, with no transaction.
func (s sandbox) sandboxDatabase(t *testing.T, admin *sql.DB) string {
	t.Helper()
	name := "baori_sandbox_" + randomSuffix(t)
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatalf("creating the database %s: %v", name, err)
	}
	t.Cleanup(func() {
		if _, err := admin.ExecContext(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("dropping the database %s: %v", name, err)
		}
	})
	return name
}

type sandboxStore struct {
	*dataapi.Store
	database string
}

func (s sandbox) openStore(t *testing.T, database string) sandboxStore {
	t.Helper()
	opened, err := dataapi.Open(t.Context(), "sandbox-"+database, s.dataAPI(database))
	if err != nil {
		t.Fatalf("opening the Data API store on %s: %v", database, err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	return sandboxStore{Store: opened, database: database}
}

// TestSandboxStoreConformance runs the store conformance suite on the real Data API, a database per test.
func TestSandboxStoreConformance(t *testing.T) {
	s := configured(t, keyCluster, keySecret)
	admin := sql.OpenDB(dataapi.NewConnector(s.dataAPI("postgres")))
	t.Cleanup(func() { _ = admin.Close() })
	reopen := func(t *testing.T, held store.Store) store.Store {
		t.Helper()
		opened := held.(sandboxStore)
		_ = opened.Close()
		return s.openStore(t, opened.database)
	}
	conformance.Store(t, conformance.Harness{
		Fresh: func(t *testing.T) store.Store {
			t.Helper()
			return s.openStore(t, s.sandboxDatabase(t, admin))
		},
		Reopen: reopen,
		Crash: func(t *testing.T, held store.Store) store.Store {
			t.Helper()
			return reopen(t, held)
		},
		Second: func(t *testing.T, held store.Store) store.Store {
			t.Helper()
			return s.openStore(t, held.(sandboxStore).database)
		},
	})
}
