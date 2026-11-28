package delivery_test

import (
	"context"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/delivery"
)

// testSecret is a synthetic secret that signs only for the test receivers.
const testSecret = "whsec-test-0123456789abcdef"

// testDeliveryID is the delivery id the send tests post under.
const testDeliveryID = "dlv_test"

// receiverHost is the name the test resolver answers for the TLS receiver; the test certificate covers it.
const receiverHost = "example.com"

// resolver answers every host with the address it is given, the seam a rebinding name is played through.
type resolver struct{ address netip.Addr }

func (r resolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{r.address}, nil
}

// dials records every address the fence dials.
type dials struct {
	mu   sync.Mutex
	seen []string
}

func (d *dials) dial(ctx context.Context, network, address string) (net.Conn, error) {
	d.mu.Lock()
	d.seen = append(d.seen, address)
	d.mu.Unlock()
	var plain net.Dialer
	return plain.DialContext(ctx, network, address)
}

func (d *dials) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.seen)
}

// receiver is a TLS receiver that records every request it gets and answers with the handler given.
type receiver struct {
	server *httptest.Server
	mu     sync.Mutex
	got    []*http.Request
	bodies [][]byte
}

func newReceiver(t *testing.T, answer http.HandlerFunc) *receiver {
	t.Helper()
	r := &receiver{}
	r.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.got, r.bodies = append(r.got, req), append(r.bodies, body)
		r.mu.Unlock()
		answer(w, req)
	}))
	t.Cleanup(r.server.Close)
	return r
}

func (r *receiver) hits() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.got)
}

// url is the receiver's address under the name the test resolver answers.
func (r *receiver) url(path string) string {
	parsed, _ := url.Parse(r.server.URL)
	return "https://" + receiverHost + ":" + parsed.Port() + path
}

// fence is a fence open to loopback for the test receivers, trusting their certificate, resolving every name to
// 127.0.0.1 and recording each dial.
func (r *receiver) fence(seen *dials) connections.Fence {
	roots := x509.NewCertPool()
	roots.AddCert(r.server.Certificate())
	return connections.OpenLoopbackForTests(connections.Fence{
		Resolver: resolver{address: netip.MustParseAddr("127.0.0.1")}, Dial: seen.dial, Roots: roots,
	})
}

// status answers every request with the status given.
func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

// fixedClock is a clock a test moves by hand.
type fixedClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fixedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fixedClock) Sleep(context.Context, time.Duration) error { return nil }

func (c *fixedClock) move(by time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(by)
	c.mu.Unlock()
}

func newClock() *fixedClock {
	return &fixedClock{now: time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)}
}

func attemptTo(target string) delivery.Attempt {
	return delivery.Attempt{
		Address: "orders", URL: target, Secret: testSecret, ID: testDeliveryID, Body: []byte(`{"version":1}`),
	}
}
