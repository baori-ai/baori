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

// @obligation AC-64
func TestDynamoFrontDeskConformanceOnTheEmulator(t *testing.T) {
	endpoint := os.Getenv(emulatorKey)
	if endpoint == "" {
		t.Fatal(emulatorKey + " is not set; bring up docker/compose.aws.yaml to run this proof")
	}
	client := awsdesk.Client{Call: &call.Client{
		Settings: aws.Settings{Region: "us-east-1", Endpoint: endpoint}, Host: awsdesk.Service,
		Service: awsdesk.Service, Credentials: func(string) string { return "test" },
	}}
	deskconformance.Run(t, deskconformance.Harness{Fresh: func(t *testing.T, now func() time.Time) frontdesk.Desk {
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
		return &awsdesk.Desk{Client: client, Table: table, Now: now}
	}})
}
