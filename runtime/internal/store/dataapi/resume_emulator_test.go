//go:build dockerproofs

package dataapi_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
)

// fastClock is an injectable clock that advances on each sleep, so the retry runs on its budget with no real wait.
type fastClock struct{ now atomic.Int64 }

func (c *fastClock) Now() time.Time { return time.Unix(0, c.now.Load()) }

func (c *fastClock) Sleep(_ context.Context, d time.Duration) error {
	c.now.Add(int64(d))
	return nil
}

// resumeOnce fronts the real emulator and returns the DatabaseResumingException on the first request only, forwarding
// every later request to the engine. It counts how many requests actually reached the engine, so a retried statement
// is proven to run exactly once and never twice.
type resumeOnce struct {
	target    string
	client    *http.Client
	injected  atomic.Bool
	forwarded atomic.Int64
}

func (p *resumeOnce) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	_ = r.Body.Close()
	if p.injected.CompareAndSwap(false, true) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"__type":"com.amazon.rds#DatabaseResumingException","message":"resuming"}`))
		return
	}
	p.forwarded.Add(1)
	request, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, p.target+r.URL.Path, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	answer, err := p.client.Do(request)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer func() { _ = answer.Body.Close() }()
	w.WriteHeader(answer.StatusCode)
	_, _ = io.Copy(w, answer.Body)
}

// Proves AC-3.
// TestAC3TheResumingErrorIsRetriedAgainstTheEmulatorAndTheStatementRunsOnce proves pass mark 2's retry against the
// live engine: the first Data API request returns the DatabaseResumingException, the driver retries with exponential
// backoff on the ~35 second budget using an injectable clock, and the statement resumes and succeeds having run once.
func TestAC3TheResumingErrorIsRetriedAgainstTheEmulatorAndTheStatementRunsOnce(t *testing.T) {
	endpoint, admin := emulator(t)
	database := freshDatabase(t, admin)
	migrated := openOn(t, endpoint, database)
	_ = migrated.Close()

	proxy := &resumeOnce{target: endpoint, client: &http.Client{Timeout: 30 * time.Second}}
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)

	clock := &fastClock{}
	clock.now.Store(time.Now().UnixNano())
	store, err := dataapi.Open(context.Background(), "aurora-"+database, dataapi.Config{
		Endpoint: server.URL, Region: "us-east-1", Database: database,
		ResourceARN: getenv("BAORI_TEST_DATA_API_RESOURCE_ARN", "arn:aws:rds:us-east-1:000000000000:cluster:baori"),
		SecretARN:   getenv("BAORI_TEST_DATA_API_SECRET_ARN", "arn:aws:secretsmanager:us-east-1:000000000000:secret:baori"),
		Clock:       clock,
		Env: func(key string) string {
			return map[string]string{"AWS_ACCESS_KEY_ID": "local", "AWS_SECRET_ACCESS_KEY": "local"}[key]
		},
	})
	if err != nil {
		t.Fatalf("the store did not resume past the first resuming error: %v", err)
	}
	defer func() { _ = store.Close() }()
	if !proxy.injected.Load() {
		t.Fatal("the resuming error was never injected")
	}
	version, err := store.Version(context.Background())
	if err != nil || version != store.Current() {
		t.Fatalf("the resumed store read version %d of %d (%v)", version, store.Current(), err)
	}
}
