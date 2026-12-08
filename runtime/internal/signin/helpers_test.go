package signin

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/store"
	storememory "github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	vendorHost = "accounts.vendor.test"
	calendar   = "calendar"
	drive      = "drive"
	ann        = "ann"
	bob        = "bob"
	public     = "https://guard.example"
	readScope  = "read"
	linkField  = "link"
	writeScope = "write"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type rig struct {
	t      *testing.T
	o      *vendortest.OAuth
	s      *Service
	store  store.SignIns
	clock  *clock
	events []Event
	mu     sync.Mutex
}

func personSignIn() *connections.SignIn {
	return &connections.SignIn{
		Kind: connections.SignInPerson, Authorize: "https://" + vendorHost + "/authorize",
		Token: "https://" + vendorHost + "/token", Revoke: "https://" + vendorHost + "/revoke",
		Scopes: []string{readScope, writeScope}, Expires: 1800,
	}
}

func table() *connections.Table {
	env := []connections.EnvKey{{Setting: "clientId", Key: "CAL_ID"}, {Setting: "clientSecret", Key: "CAL_SECRET"}}
	return &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		calendar: {Driver: "google-workspace", Env: env, Hosts: []string{vendorHost}, SignIn: personSignIn(), EndUser: true},
		drive:    {Driver: "drive", Env: env, Hosts: []string{vendorHost}, SignIn: personSignIn()},
		"keyed":  {Driver: "keyed", Hosts: []string{vendorHost}},
	}}
}

func newRig(t *testing.T) *rig {
	t.Helper()
	return newRigOn(t, storememory.NewSignIns())
}

func newRigOn(t *testing.T, kept store.SignIns) *rig {
	t.Helper()
	o := vendortest.NewOAuth(vendorHost)
	t.Cleanup(o.Close)
	start := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	r := &rig{t: t, o: o, store: kept, clock: &clock{now: start}}
	r.s = r.service(table())
	return r
}

func (r *rig) service(tab *connections.Table) *Service {
	r.t.Helper()
	o := r.o
	fence := connections.OpenLoopbackForTests(connections.Fence{
		Resolver: vendortest.NewResolver().Answer(vendorHost, "127.0.0.1"), Dial: o.Dial, Roots: o.Roots(),
	})
	env := map[string]string{"CAL_ID": "client-id", "CAL_SECRET": o.Secret}
	s, err := New(Config{
		Table: tab, Store: r.store, Key: memorytest.Derive(r.t, bytes.Repeat([]byte{3}, 32)).SignIn,
		Env:     func(key string) string { return env[key] },
		Network: func(name string) http.RoundTripper { return tab.Network(name, fence, 1<<20) },
		Public:  public + "/", Now: r.clock.Now,
		Record: func(e Event) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.events = append(r.events, e)
		},
	})
	if err != nil {
		r.t.Fatal(err)
	}
	return s
}

func (r *rig) client() *http.Client {
	return &http.Client{
		Transport:     r.o.Transport(),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// approve plays the person at the vendor: it follows the authorize address as the given account and gives back the
// redirect's query.
func (r *rig) approve(address, account string, extra string) url.Values {
	r.t.Helper()
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet,
		address+"&account="+account+extra, nil)
	response, err := r.client().Do(request)
	if err != nil {
		r.t.Fatalf("the vendor did not answer: %v", err)
	}
	_ = response.Body.Close()
	back, err := url.Parse(response.Header.Get("Location"))
	if err != nil || !strings.HasPrefix(back.String(), public+BackPath) {
		r.t.Fatalf("the vendor sent back to %q", response.Header.Get("Location"))
	}
	return back.Query()
}

func (r *rig) link(connection, actor string) string {
	r.t.Helper()
	address, err := r.s.MintLink(connection, memory.DefaultTenant, actor)
	if err != nil {
		r.t.Fatal(err)
	}
	return strings.TrimPrefix(address, public+StartPath+"?link=")
}

// signIn runs the whole flow for an actor and gives the outcome.
func (r *rig) signIn(connection, actor string) Outcome {
	r.t.Helper()
	address, err := r.s.Start(r.link(connection, actor))
	if err != nil {
		r.t.Fatal(err)
	}
	return r.s.Back(context.Background(), r.approve(address, actor, ""))
}

func (r *rig) row(connection, actor string) (store.SignIn, error) {
	return r.store.ReadSignIn(connection, memory.DefaultTenant, actor)
}
