package connector_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/signin"
	storememory "github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	zendeskSite   = "acme.zendesk.com"
	zendeskName   = "zendesk-tickets"
	zendeskSecret = "fixture-client-secret"
	zendeskGuard  = "https://guard.example"
	ticketIDField = "ticket_id"
	bodyField     = "body"
	commentField  = "comment"
	openStatus    = "open"
	nextCursor    = "c100"
	readScope     = "read"
	ticketField   = "ticket"
	statusField   = "status"
	ticketJSON    = `{"ticket":{"id":1,"subject":"Order arrived damaged","status":"open"},` +
		`"users":[{"id":501,"name":"An Example Customer","email":"customer@example.com"}]}`
)

// zendesk is the guard holding the five Zendesk tools exactly as the build makes them, signed in through the hosted
// sign-in against the fixture OAuth server, and calling the fixture API through the fence on the account's own host.
type zendesk struct {
	t        *testing.T
	executor *connector.Executor
	api      *vendortest.Server
	oauth    *vendortest.OAuth
	tokens   *signin.Service
	logs     *bytes.Buffer
	waits    []time.Duration
	access   string
	code     string
	state    string
	events   []signin.Event
}

func zendeskTable() *connections.Table {
	at := "https://" + zendeskSite
	return &connections.Table{Format: 1, Connections: map[string]connections.Connection{zendeskName: {
		Driver: "zendesk", Hosts: []string{zendeskSite}, Server: at + "/api/v2",
		Settings: map[string]any{"site": zendeskSite},
		Env: []connections.EnvKey{
			{Setting: "clientId", Key: "ZENDESK_CLIENT_ID"}, {Setting: "clientSecret", Key: "ZENDESK_CLIENT_SECRET"},
		},
		SignIn: &connections.SignIn{
			Kind: connections.SignInPerson, Authorize: at + "/authorize", Token: at + "/token",
			Revoke: at + "/api/v2/oauth/tokens/current", RevokeMethod: connections.RevokeDelete, TokenScope: true,
			RotatesRefresh: true,
			Scopes:         []string{readScope, "tickets:read", "tickets:write"},
		},
	}}}
}

func newZendesk(t *testing.T) *zendesk {
	t.Helper()
	tools, err := connections.LoadTools("testdata/zendesk-tools.json")
	if err != nil {
		t.Fatal(err)
	}
	table := zendeskTable()
	z := &zendesk{t: t, api: vendortest.New(zendeskSite), oauth: vendortest.NewOAuth(zendeskSite), logs: &bytes.Buffer{}}
	t.Cleanup(z.api.Close)
	t.Cleanup(z.oauth.Close)
	z.oauth.Set(func(s *vendortest.OAuthScript) { s.RequireScope, s.Rotate = true, true })
	env := func(key string) string {
		return map[string]string{"ZENDESK_CLIENT_ID": "client-id", "ZENDESK_CLIENT_SECRET": zendeskSecret}[key]
	}
	signInFence := connections.Fence{
		Resolver: vendortest.NewResolver().Answer(zendeskSite, "203.0.113.30"), Dial: z.oauth.Dial,
		Roots: z.oauth.Roots(),
	}
	z.tokens, err = signin.New(signin.Config{
		Table: table, Store: storememory.NewSignIns(), Key: memorytest.Derive(t, bytes.Repeat([]byte{5}, 32)).SignIn,
		Env: env, Public: zendeskGuard + "/", Record: func(event signin.Event) { z.events = append(z.events, event) },
		Network: func(name string) http.RoundTripper { return table.Network(name, signInFence, 1<<20) },
	})
	if err != nil {
		t.Fatal(err)
	}
	z.executor = &connector.Executor{Tools: tools, Source: connector.Source{
		Table: table, Env: env, Logger: slog.New(slog.NewTextHandler(z.logs, nil)), Tokens: z.tokens,
		Fence: connections.Fence{
			Resolver: vendortest.NewResolver().Answer(zendeskSite, "203.0.113.31"), Dial: z.api.Dial,
			Roots: z.api.Roots(),
		},
	}, Sleep: func(_ context.Context, wait time.Duration) error {
		z.waits = append(z.waits, wait)
		return nil
	}}
	z.signIn()
	return z
}

// signIn plays the agent at Zendesk: the guard's link, the authorize address, the person approving, and back.
func (z *zendesk) signIn() {
	z.t.Helper()
	link, err := z.tokens.MintLink(zendeskName, memory.DefaultTenant, "ann")
	if err != nil {
		z.t.Fatal(err)
	}
	address, err := z.tokens.Start(strings.TrimPrefix(link, zendeskGuard+signin.StartPath+"?link="))
	if err != nil {
		z.t.Fatal(err)
	}
	client := &http.Client{
		Transport:     z.oauth.Transport(),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, address+"&account=ann", nil)
	response, err := client.Do(request)
	if err != nil {
		z.t.Fatal(err)
	}
	_ = response.Body.Close()
	back, _ := url.Parse(response.Header.Get("Location"))
	z.code, z.state = back.Query().Get("code"), back.Query().Get("state")
	if got := z.tokens.Back(context.Background(), back.Query()); got.Kind != "signed-in" {
		z.t.Fatalf("the sign-in gave %+v", got)
	}
	z.access = z.tokens.Secrets(zendeskName, memory.DefaultTenant, "ann")[0]
}

func (z *zendesk) call(grant string, input map[string]any) (any, error) {
	z.t.Helper()
	tool, ok := z.executor.Tools.Find(zendeskName + "/" + grant)
	if !ok {
		z.t.Fatalf("%s is not among the built tools", grant)
	}
	ctx := connector.WithActor(connector.WithOperation(context.Background(), "op-zd"),
		events.Actor{Kind: events.ActorKey, Name: "ann"})
	return z.executor.Run(ctx, tool, input)
}

func (z *zendesk) sentQuery(at int) url.Values {
	z.t.Helper()
	seen := z.api.Seen()
	if len(seen) <= at {
		z.t.Fatalf("only %d requests were sent", len(seen))
	}
	query, _ := url.ParseQuery(seen[at].Query)
	return query
}
