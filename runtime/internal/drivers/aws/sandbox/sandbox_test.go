//go:build awssandbox

package sandbox_test

import (
	"context"
	"crypto/rand"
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
	sandboxName  = "sandbox"
)

// deploying names every setting a test that attaches and deploys an environment needs, the base image the function
// holds before its first signed deploy among them.
func deploying() []string {
	return []string{keyImage, keyPayload, keySignature, keyPublic, driver.KeyBaseImage}
}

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
	wanted := drivers.Environment{Name: sandboxName, Company: companyName(time.Now(), rand.Reader)}
	environment := drivers.EnvironmentRef{Location: location, ID: driver.EnvironmentID(location, wanted)}
	t.Cleanup(func() { removeAtEnd(t, made, environment) })
	if _, err := made.AttachEnvironment(ctx, location, wanted); err != nil {
		t.Fatal(err)
	}
	if _, err := made.Deploy(ctx, environment, drivers.ImageRef{
		Repository: repository, Digest: digest,
		Payload: mustRead(t, os.Getenv(keyPayload)), Signature: mustRead(t, os.Getenv(keySignature)),
	}); err != nil {
		t.Fatal(err)
	}
	return made, environment
}

// removeAtEnd removes the environment when the test ends, registered before the attach so a part-way attach is
// removed too, and fails the test when Remove leaves a running piece.
func removeAtEnd(t *testing.T, made *driver.Driver, environment drivers.EnvironmentRef) {
	t.Helper()
	if _, err := made.Remove(context.Background(), environment); err != nil {
		t.Errorf("removing %s at the end of the test: %v", environment.ID, err)
	}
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
	s := configured(t, deploying()...)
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
	opened, err := dataapi.Open(t.Context(), sandboxName, dataapi.Config{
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
	s := configured(t, deploying()...)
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

// The A6 measure: how many items it writes, how often it polls and how long AWS states its sweep may take.
const (
	ttlItems     = 3
	ttlPoll      = time.Minute
	ttlThreshold = 48 * time.Hour
)

// ttlProbe is one item the lag test watches: its key, its ends time and when the sweep was seen to remove it.
type ttlProbe struct {
	key     desk.Key
	ends    time.Time
	removed time.Time
}

// @obligation AC-10
// A6: the DynamoDB TTL lag. TestSandboxDynamoTTLLag writes ttlItems items that expire a minute later, then polls
// every ttlPoll until the table's sweep has removed each one, and prints each item's lag in seconds after its ends
// time and the largest, the number item A6 of docs/drivers/aws.md records. It passes only when every item was removed
// within ttlThreshold, the 48 hours AWS states for its sweep, and the desk's own Get never returned an item at or
// after its ends time while the row was still there. Run it with go test -timeout 49h; it stops at the test deadline.
func TestSandboxDynamoTTLLag(t *testing.T) {
	s := configured(t)
	client := frontdesk.Client{Call: s.client(frontdesk.Service)}
	table := "baori-sandbox-ttl"
	if _, err := client.CreateTable(t.Context(), table, map[string]string{sandboxTag: nightly}); err != nil {
		t.Fatal(err)
	}
	written := time.Now()
	live := &frontdesk.Desk{Client: client, Table: table, Now: time.Now}
	raw := &frontdesk.Desk{Client: client, Table: table, Now: func() time.Time { return written }}
	probes := writeProbes(t, live, written)
	deadline := written.Add(ttlThreshold + time.Minute)
	if until, ok := t.Deadline(); ok && until.Add(-time.Minute).Before(deadline) {
		deadline = until.Add(-time.Minute)
	}
	ticker := time.NewTicker(ttlPoll)
	defer ticker.Stop()
	for !allRemoved(probes) && time.Now().Before(deadline) {
		<-ticker.C
		checkProbes(t, live, raw, probes)
	}
	reportLag(t, probes)
}

func writeProbes(t *testing.T, d *frontdesk.Desk, written time.Time) []*ttlProbe {
	t.Helper()
	probes := make([]*ttlProbe, 0, ttlItems)
	for i := range ttlItems {
		ends := written.Add(time.Minute + time.Duration(i)*time.Second)
		key := desk.Key{Tenant: sandboxName, Kind: desk.StatusCard, Name: ends.UTC().Format(time.RFC3339Nano)}
		item := desk.Item{Key: key, Value: json.RawMessage(`{}`), ExpiresAt: ends}
		if _, err := d.Put(t.Context(), desk.Put{Item: item}); err != nil {
			t.Fatal(err)
		}
		probes = append(probes, &ttlProbe{key: key, ends: ends})
	}
	return probes
}

func allRemoved(probes []*ttlProbe) bool {
	for _, p := range probes {
		if p.removed.IsZero() {
			return false
		}
	}
	return true
}

// checkProbes reads each item still there twice: through the desk as the guard does, which must read nothing once
// its ends time has passed, and through a desk whose clock stays at the write, which sees the row until the sweep
// removes it.
func checkProbes(t *testing.T, live, raw *frontdesk.Desk, probes []*ttlProbe) {
	t.Helper()
	for _, p := range probes {
		if !p.removed.IsZero() {
			continue
		}
		now := time.Now()
		_, shown, err := live.Get(t.Context(), p.key)
		if err != nil {
			t.Fatal(err)
		}
		if shown && !now.Before(p.ends) {
			t.Errorf("A6 the desk read %s at %s, after its ends time %s", p.key.Name, now.UTC(), p.ends.UTC())
		}
		_, there, err := raw.Get(t.Context(), p.key)
		if err != nil {
			t.Fatal(err)
		}
		if !there {
			p.removed = now
		}
	}
}

func reportLag(t *testing.T, probes []*ttlProbe) {
	t.Helper()
	largest := time.Duration(0)
	for _, p := range probes {
		if p.removed.IsZero() {
			t.Errorf("A6 item %s, ends %s, was not removed within %s", p.key.Name, p.ends.UTC(), ttlThreshold)
			continue
		}
		lag := p.removed.Sub(p.ends)
		largest = max(largest, lag)
		t.Logf("A6 item %s ends %s, removed by %s: lag %.0f seconds", p.key.Name, p.ends.UTC(),
			p.removed.UTC(), lag.Seconds())
	}
	t.Logf("A6 measured DynamoDB TTL lag: at most %.0f seconds over %d items, polled every %s, so to within one "+
		"poll (threshold %s)", largest.Seconds(), len(probes), ttlPoll, ttlThreshold)
}

// latenessWindow is how long past its at() time A7 keeps the environment, so the wake can fire before Remove deletes
// its schedule group.
const latenessWindow = 3 * time.Minute

// A7: the scheduler's lateness, how long after its at() time a one-time wake reaches the function. Nothing else
// invokes the function, so the first START line after at() in its log group is the delivery; the test keeps the
// environment until latenessWindow past at(), then names the log group to read it from.
func TestSandboxSchedulerLateness(t *testing.T) {
	s := configured(t, deploying()...)
	made, environment := s.deployed(t)
	at := time.Now().Add(2 * time.Minute).UTC()
	if err := made.Schedule(t.Context(), environment, drivers.Wake{
		ID: "sandbox-lateness", Kind: drivers.WakeOnce,
		At: at,
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-t.Context().Done():
		t.Fatal("the test ended before the wake could fire")
	case <-time.After(time.Until(at.Add(latenessWindow))):
	}
	t.Logf("A7 at() armed for %s; the first START after it in log group /aws/lambda/%s is the delivery", at,
		environment.ID)
}
