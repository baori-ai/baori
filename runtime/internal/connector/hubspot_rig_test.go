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
	hubSpotAPI      = "api.hubapi.com"
	hubSpotApp      = "app.hubspot.com"
	hubSpotName     = "hubspot"
	hubSpotSecret   = "fixture-client-secret"
	hubSpotID       = "fixture-client-id"
	hubSpotGuard    = "https://guard.example"
	hubSpotExchange = "/oauth/2026-09/token"
	hubSpotRevoke   = "/oauth/2026-03/token/revoke"
	hsContact       = "contactId"
	hsDeal          = "dealId"
	hsProperties    = "properties"
	hsSignedIn      = "signed-in"
	hsPerson        = "ann"
	hsClientID      = "clientId"
	hsClientSecret  = "clientSecret"
	hsAmount        = "amount"
	contactJSON     = `{"id":"501","properties":{"email":"robin.example@example.com","firstname":"Robin"}}`
)

// hubSpot is the guard holding the nine HubSpot tools as the build makes them, signed in through the hosted sign-in
// against the fixture OAuth server on HubSpot's date-versioned paths, and calling the fixture API through the fence.
type hubSpot struct {
	t        *testing.T
	executor *connector.Executor
	api      *vendortest.Server
	oauth    *vendortest.OAuth
	tokens   *signin.Service
	logs     *bytes.Buffer
	waits    []time.Duration
	now      time.Time
	access   string
	code     string
	state    string
	address  string
	events   []signin.Event
}

func hubSpotTable(token string) *connections.Table {
	at := "https://" + hubSpotAPI
	return &connections.Table{Format: 1, Connections: map[string]connections.Connection{hubSpotName: {
		Driver: "hubspot", Hosts: []string{hubSpotAPI}, Server: at,
		Env: []connections.EnvKey{
			{Setting: hsClientID, Key: "HUBSPOT_CLIENT_ID"}, {Setting: hsClientSecret, Key: "HUBSPOT_CLIENT_SECRET"},
		},
		SignIn: &connections.SignIn{
			Kind: connections.SignInPerson, Authorize: "https://" + hubSpotApp + "/oauth/authorize", Token: at + token,
			Revoke: at + hubSpotRevoke, RevokeMethod: http.MethodPost,
			Scopes: []string{
				"oauth", "crm.objects.contacts.read", "crm.objects.contacts.write", "crm.objects.deals.read",
				"crm.objects.deals.write",
			},
		},
	}}}
}

func hubSpotEnv(key string) string {
	return map[string]string{"HUBSPOT_CLIENT_ID": hubSpotID, "HUBSPOT_CLIENT_SECRET": hubSpotSecret}[key]
}

func newHubSpot(t *testing.T) *hubSpot {
	t.Helper()
	return newHubSpotAt(t, hubSpotExchange)
}

func newHubSpotAt(t *testing.T, token string) *hubSpot {
	t.Helper()
	tools, err := connections.LoadTools("testdata/hubspot-tools.json")
	if err != nil {
		t.Fatal(err)
	}
	table := hubSpotTable(token)
	h := &hubSpot{
		t: t, api: vendortest.New(hubSpotAPI), oauth: vendortest.NewOAuth(hubSpotAPI, hubSpotApp),
		logs: &bytes.Buffer{}, now: time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC),
	}
	t.Cleanup(h.api.Close)
	t.Cleanup(h.oauth.Close)
	h.oauth.Set(func(s *vendortest.OAuthScript) { s.ExpiresIn = 1800 })
	env := hubSpotEnv
	signInFence := connections.Fence{
		Resolver: vendortest.NewResolver().Answer(hubSpotAPI, "203.0.113.40"), Dial: h.oauth.Dial,
		Roots: h.oauth.Roots(),
	}
	h.tokens, err = signin.New(signin.Config{
		Table: table, Store: storememory.NewSignIns(), Key: memorytest.Derive(t, bytes.Repeat([]byte{6}, 32)).SignIn,
		Env: env, Public: hubSpotGuard + "/", Record: func(event signin.Event) { h.events = append(h.events, event) },
		Network: func(name string) http.RoundTripper { return table.Network(name, signInFence, 1<<20) },
		Now:     func() time.Time { return h.now },
	})
	if err != nil {
		t.Fatal(err)
	}
	h.executor = &connector.Executor{Tools: tools, Now: func() time.Time { return h.now }, Source: connector.Source{
		Table: table, Env: env, Logger: slog.New(slog.NewTextHandler(h.logs, nil)), Tokens: h.tokens,
		Fence: connections.Fence{
			Resolver: vendortest.NewResolver().Answer(hubSpotAPI, "203.0.113.41"), Dial: h.api.Dial,
			Roots: h.api.Roots(),
		},
	}, Sleep: func(_ context.Context, wait time.Duration) error {
		h.waits = append(h.waits, wait)
		return nil
	}}
	h.signIn()
	return h
}

// signIn plays the person at HubSpot: the guard's link, the authorize address, the approval, and back.
func (h *hubSpot) signIn() {
	h.t.Helper()
	link, err := h.tokens.MintLink(hubSpotName, memory.DefaultTenant, hsPerson)
	if err != nil {
		h.t.Fatal(err)
	}
	h.address, err = h.tokens.Start(strings.TrimPrefix(link, hubSpotGuard+signin.StartPath+"?link="))
	if err != nil {
		h.t.Fatal(err)
	}
	client := &http.Client{
		Transport:     h.oauth.Transport(),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, h.address+"&account="+hsPerson, nil)
	response, err := client.Do(request)
	if err != nil {
		h.t.Fatal(err)
	}
	_ = response.Body.Close()
	back, _ := url.Parse(response.Header.Get("Location"))
	h.code, h.state = back.Query().Get("code"), back.Query().Get("state")
	if got := h.tokens.Back(context.Background(), back.Query()); got.Kind != hsSignedIn {
		h.t.Fatalf("the sign-in gave %+v", got)
	}
	h.access = h.tokens.Secrets(hubSpotName, memory.DefaultTenant, hsPerson)[0]
}

func (h *hubSpot) call(grant string, input map[string]any) (any, error) {
	h.t.Helper()
	tool, ok := h.executor.Tools.Find(hubSpotName + "/" + grant)
	if !ok {
		h.t.Fatalf("%s is not among the built tools", grant)
	}
	ctx := connector.WithActor(connector.WithOperation(context.Background(), "op-hs"),
		events.Actor{Kind: events.ActorKey, Name: hsPerson})
	return h.executor.Run(ctx, tool, input)
}

func searchFor(value string, more map[string]any) map[string]any {
	input := map[string]any{"filterGroups": []any{map[string]any{"filters": []any{map[string]any{"value": value}}}}}
	for name, held := range more {
		input[name] = held
	}
	return input
}
