//go:build awssandbox

package sandbox_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/s3"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
	desk "github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// The sandbox settings: the account and region, the signed image (repository@digest with its payload, signature and
// public key files) and, for the Aurora resume, the paused cluster and its secret.
const (
	keyRegion    = "BAORI_AWS_SANDBOX_REGION"
	keyImage     = "BAORI_AWS_SANDBOX_IMAGE"
	keyPayload   = "BAORI_AWS_SANDBOX_PAYLOAD"
	keySignature = "BAORI_AWS_SANDBOX_SIGNATURE"
	keyPublic    = "BAORI_AWS_SANDBOX_KEY"
	keyCluster   = "BAORI_AWS_SANDBOX_CLUSTER_ARN"
	keySecret    = "BAORI_AWS_SANDBOX_SECRET_ARN" //nolint:gosec // the name of an environment key
	sandboxTag   = "baori:sandbox"
	nightly      = "nightly"
)

type sandbox struct {
	account, region string
}

// configured fails the test unless a sandbox account and every setting it names are set.
func configured(t *testing.T, keys ...string) sandbox {
	t.Helper()
	s := sandbox{account: os.Getenv(aws.SandboxKey), region: os.Getenv(keyRegion)}
	if s.account == "" || s.region == "" {
		t.Fatal(aws.SandboxKey + " and " + keyRegion + " are not set; this layer 3 test needs a sandbox account")
	}
	for _, key := range keys {
		if os.Getenv(key) == "" {
			t.Fatal(key + " is not set")
		}
	}
	return s
}

func (s sandbox) client(service string) *call.Client {
	return &call.Client{
		Settings: aws.From(os.Getenv, s.region), Host: service, Service: service,
		Credentials: os.Getenv,
	}
}

// deployed attaches a fresh environment in the sandbox and deploys the signed image, removing it at the end.
func (s sandbox) deployed(t *testing.T) (*driver.Driver, drivers.EnvironmentRef) {
	t.Helper()
	key, err := imagesig.ParseKey(mustRead(t, os.Getenv(keyPublic)))
	if err != nil {
		t.Fatal(err)
	}
	repository, digest, _ := strings.Cut(os.Getenv(keyImage), "@")
	made, err := driver.ForDeploy(os.Getenv, key, "env")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	location, err := made.CreateLocation(ctx, drivers.Location{
		Account: s.account, Region: s.region,
		Tags: map[string]string{sandboxTag: nightly},
	})
	if err != nil {
		t.Fatal(err)
	}
	environment, err := made.AttachEnvironment(ctx, location, drivers.Environment{
		Name:    "sandbox",
		Company: "baori-" + time.Now().UTC().Format("0102150405"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = made.Remove(context.Background(), environment) })
	if _, err := made.Deploy(ctx, environment, drivers.ImageRef{
		Repository: repository, Digest: digest,
		Payload: mustRead(t, os.Getenv(keyPayload)), Signature: mustRead(t, os.Getenv(keySignature)),
	}); err != nil {
		t.Fatal(err)
	}
	return made, environment
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // a path the sandbox operator configured
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// A1: the cold start of the runtime image, the first invocation after every warm copy is removed.
func TestSandboxColdStart(t *testing.T) {
	s := configured(t, keyImage, keyPayload, keySignature, keyPublic)
	made, environment := s.deployed(t)
	if err := made.Sleep(t.Context(), environment); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if err := made.Wake(t.Context(), environment); err != nil {
		t.Fatal(err)
	}
	cold := time.Since(started)
	started = time.Now()
	if err := made.Wake(t.Context(), environment); err != nil {
		t.Fatal(err)
	}
	t.Logf("A1 real-AWS cold start %v, warm %v", cold, time.Since(started))
}

// A2: the Aurora Serverless v2 resume time on the first Data API statement to a paused cluster.
func TestSandboxAuroraResume(t *testing.T) {
	s := configured(t, keyCluster, keySecret)
	started := time.Now()
	opened, err := dataapi.Open(t.Context(), "sandbox", dataapi.Config{
		Endpoint: aws.From(os.Getenv, s.region).EndpointFor(dataapi.Service), Region: s.region,
		ResourceARN: os.Getenv(keyCluster), SecretARN: os.Getenv(keySecret), Database: "postgres", Env: os.Getenv,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	t.Logf("A2 real-AWS Aurora resume and open %v", time.Since(started))
}

// A3: the account concurrency limit, read from Lambda's account settings, and a provisioned copy taking effect.
func TestSandboxConcurrency(t *testing.T) {
	s := configured(t, keyImage, keyPayload, keySignature, keyPublic)
	var settings struct {
		Limits struct {
			Concurrent int `json:"ConcurrentExecutions"`
			Unreserved int `json:"UnreservedConcurrentExecutions"`
		} `json:"AccountLimit"`
	}
	if err := s.client("lambda").REST(t.Context(), "GET", "/2016-08-19/account-settings", nil, nil,
		&settings); err != nil {
		t.Fatal(err)
	}
	made, environment := s.deployed(t)
	started := time.Now()
	if err := made.ApplyScaling(t.Context(), environment, drivers.Scaling{Lanes: 2, Reserved: 1}); err != nil {
		t.Fatal(err)
	}
	t.Logf("A3 real-AWS account limit %d, unreserved %d, provisioned copy applied in %v", settings.Limits.Concurrent,
		settings.Limits.Unreserved, time.Since(started))
}

// A5: the S3 lifecycle timing, recorded as when a one-day rule was written, read back on the next nightly run.
func TestSandboxLifecycleTiming(t *testing.T) {
	s := configured(t)
	bucket := s3.Client{Call: s.client(s3.Service)}
	name := "baori-sandbox-lifecycle-" + s.account
	rule := []s3.Rule{{ID: "sandbox-timing", Prefix: "timing/", ExpireDays: 1}}
	if err := bucket.CreateBucket(t.Context(), name, map[string]string{sandboxTag: nightly}, rule); err != nil {
		t.Fatal(err)
	}
	read, err := bucket.Lifecycle(t.Context(), name)
	if err != nil || len(read) != 1 {
		t.Fatalf("the rule reads %+v %v", read, err)
	}
	t.Logf("A5 lifecycle rule written at %s; the nightly run records when timing/ objects go", time.Now().UTC())
}

// A6: the DynamoDB TTL lag, how long after its expiry the sweep removes an item, polled for at most 48 hours across
// nightly runs; one run records the item and its expiry.
func TestSandboxDynamoTTLLag(t *testing.T) {
	s := configured(t)
	client := frontdesk.Client{Call: s.client(frontdesk.Service)}
	table := "baori-sandbox-ttl"
	if _, err := client.CreateTable(t.Context(), table, map[string]string{sandboxTag: nightly}); err != nil {
		t.Fatal(err)
	}
	ends := time.Now().Add(time.Minute)
	d := &frontdesk.Desk{Client: client, Table: table, Now: time.Now}
	key := desk.Key{Tenant: "sandbox", Kind: desk.StatusCard, Name: ends.Format(time.RFC3339)}
	if _, err := d.Put(t.Context(), desk.Put{Item: desk.Item{
		Key: key, Value: json.RawMessage(`{}`),
		ExpiresAt: ends,
	}}); err != nil {
		t.Fatal(err)
	}
	t.Logf("A6 item %s expires at %s; the nightly run records when the sweep removed it", key.Name, ends.UTC())
}

// A7: the scheduler's lateness, how long after its at() time a one-time wake reaches the function.
func TestSandboxSchedulerLateness(t *testing.T) {
	s := configured(t, keyImage, keyPayload, keySignature, keyPublic)
	made, environment := s.deployed(t)
	at := time.Now().Add(2 * time.Minute).UTC()
	if err := made.Schedule(t.Context(), environment, drivers.Wake{
		ID: "sandbox-lateness", Kind: drivers.WakeOnce,
		At: at,
	}); err != nil {
		t.Fatal(err)
	}
	t.Logf("A7 at() armed for %s; the function's log gives the delivery time", at)
}
