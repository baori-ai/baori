//go:build dockerproofs

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	awsdesk "github.com/baori-ai/baori/runtime/internal/drivers/aws/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
)

// aheadClock is a guard clock a year ahead of the wall clock, so the emulator's TTL sweep never removes an item the
// test is about to read.
type aheadClock struct{}

func (aheadClock) Now() time.Time { return time.Now().UTC().AddDate(1, 0, 0) }

func (aheadClock) Sleep(context.Context, time.Duration) error { return nil }

// scanScopes reads the scope of every item in the desk table, straight from DynamoDB.
func scanScopes(t *testing.T, client *call.Client, table string) []string {
	t.Helper()
	var out struct {
		Items []map[string]map[string]string `json:"Items"`
	}
	if err := client.JSON(context.Background(), "1.0", "DynamoDB_20120810.Scan", map[string]any{"TableName": table},
		&out); err != nil {
		t.Fatalf("scanning the desk table: %v", err)
	}
	scopes := []string{}
	for _, item := range out.Items {
		scopes = append(scopes, item["pk"]["S"])
	}
	slices.Sort(scopes)
	return scopes
}

// awsTenantEnv is the guard's environment on the emulator: the AWS target, its desk table and the tenant acme.
func awsTenantEnv(endpoint, table string) func(string) string {
	const credential = "test"
	values := map[string]string{
		storewire.KeyTarget: storewire.TargetAWS, storewire.KeyDeskTable: table, storewire.KeyTenant: tenantAcme,
		"AWS_REGION": "us-east-1", "BAORI_DRIVERS_AWS_ENDPOINT": endpoint,
		eventbridge.KeyAccess: credential, eventbridge.KeySecret: credential,
	}
	return func(key string) string { return values[key] }
}

// @obligation AC-15
// TestOnAWSDeskItemsCarryTheRunTenant starts the guard's store with BAORI_TARGET=aws and BAORI_TENANT=acme on the
// emulator, then has a run take a wake claim, a repeat key and a status card: every item in the DynamoDB table is
// scoped under acme, none under an empty tenant, and the run itself carries acme.
func TestOnAWSDeskItemsCarryTheRunTenant(t *testing.T) {
	endpoint := os.Getenv("BAORI_TEST_AWS_EMULATOR")
	if endpoint == "" {
		t.Fatal("BAORI_TEST_AWS_EMULATOR is not set; bring up docker/compose.aws.yaml to run this proof")
	}
	raw := &call.Client{
		Settings: aws.Settings{Region: "us-east-1", Endpoint: endpoint}, Host: awsdesk.Service,
		Service: awsdesk.Service, Credentials: awsTenantEnv(endpoint, ""),
	}
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	table := "baori-desk-tenant-" + hex.EncodeToString(suffix)
	if _, err := (awsdesk.Client{Call: raw}).CreateTable(context.Background(), table, nil); err != nil {
		t.Fatalf("creating the desk table: %v", err)
	}
	s := servingOn(storeMemory)
	s.clock, s.env = aheadClock{}, awsTenantEnv(endpoint, table)
	takesDeskItems(t, &s)
	scopes := scanScopes(t, raw, table)
	want := []string{"status-card:acme", "wake-claim:acme", "webhook-dedup:acme"}
	if !slices.Equal(scopes, want) {
		t.Fatalf("the desk holds the scopes %v, want %v", scopes, want)
	}
	for _, scope := range scopes {
		if strings.HasSuffix(scope, ":") {
			t.Fatalf("an item is scoped under an empty tenant: %s", scope)
		}
	}
}
