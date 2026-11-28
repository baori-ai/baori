package delivery_test

import (
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// The previous secret of a rotation in the tests: its env key and an obviously fake value.
const (
	previousName  = secretName + "_OLD"
	previousValue = "fake-previous-orders-secret"
)

// env is the guard environment in a test: the secrets by name, and every name read, in order.
type env struct {
	mu     sync.Mutex
	values map[string]string
	asked  []string
}

func (e *env) read(name string) (string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked = append(e.asked, name)
	value, set := e.values[name]
	return value, set
}

func (e *env) set(name, value string) {
	e.mu.Lock()
	e.values[name] = value
	e.mu.Unlock()
}

// newRotationBench is a bench whose orders address rotates its secret until the time given, over a test environment.
func newRotationBench(t *testing.T, until time.Time) (*bench, *env) {
	t.Helper()
	b := newBench(t, status200())
	e := &env{values: map[string]string{secretName: testSecret, previousName: previousValue}}
	b.wired = delivery.New(delivery.Options{
		Store: b.store, Scheduler: b.recorder, Table: b.read, Secrets: e.read, Fence: b.recv.fence(&dials{}),
		Now: b.clock.Now, Sleep: b.clock.Sleep, Logger: slog.New(slog.NewTextHandler(b.logs, nil)),
	})
	b.mu.Lock()
	b.table = &entries.Table{Deliveries: map[string]entries.Delivery{"orders": {
		URL: b.recv.url("/in"), Secret: secretName, PreviousSecret: previousName, PreviousUntil: until,
	}}}
	b.mu.Unlock()
	return b, e
}

// verifiesWith says whether a receiver holding only the secret given verifies the request n the bench's receiver got.
func (b *bench) verifiesWith(secret string, n int) bool {
	b.recv.mu.Lock()
	defer b.recv.mu.Unlock()
	return signing.Verify(signing.Request{
		Scheme: signing.SchemeHMAC, Secret: secret, Header: b.recv.got[n].Header, Body: b.recv.bodies[n],
		Now: b.clock.Now(), Headers: signing.DeliveryHeaders(),
	}) == nil
}

// secretsAppearNowhere checks no secret value is in the log, a run record or what a receiver got besides the
// signature header.
func secretsAppearNowhere(t *testing.T, b *bench, runs, values []string) {
	t.Helper()
	held := b.logs.String()
	for _, runID := range runs {
		run, _, _ := b.store.LoadRun(runID)
		record, _ := json.Marshal(run)
		held += string(record)
	}
	b.recv.mu.Lock()
	for i, request := range b.recv.got {
		header := request.Header.Clone()
		header.Del(signing.DeliverySignatureHeader)
		dump, _ := json.Marshal(header)
		held += string(dump) + string(b.recv.bodies[i])
	}
	b.recv.mu.Unlock()
	for _, value := range values {
		if strings.Contains(held, value) {
			t.Errorf("a secret value is held in the log, a run record or a request")
		}
	}
}
