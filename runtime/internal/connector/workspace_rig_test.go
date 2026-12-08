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
	gmailHost     = "gmail.googleapis.com"
	calendarHost  = "www.googleapis.com"
	googleOAuth   = "oauth2.googleapis.com"
	googleAccount = "accounts.google.com"
	wsName        = "workspace"
	wsGuard       = "https://guard.example"
	wsClientID    = "planted-workspace-client-id"
	wsOperation   = "op_0a1b2c3d4e5f"
	wsAnn         = "ann"
	wsBob         = "bob"
	wsScopes      = "https://www.googleapis.com/auth/"
	profileJSON   = `{"emailAddress":"ann@example.com"}`
	wsRobin       = "robin@example.com"
	wsNoItems     = `{"items":[]}`
	wsRevoked     = "revoked"
	wsSubject     = "subject"
)

// workspace is the guard holding the five Google Workspace tools as the build makes them, two people signed in
// through the hosted sign-in against the fixture Google OAuth server, calling the fixture Gmail and Calendar hosts
// through the fence.
type workspace struct {
	t        *testing.T
	rig      personRig
	executor *connector.Executor
	api      *vendortest.Server
	oauth    *vendortest.OAuth
	tokens   *signin.Service
	logs     *bytes.Buffer
	waits    []time.Duration
	events   []signin.Event
	now      time.Time
	access   map[string]string
}

func workspaceTable() *connections.Table {
	return &connections.Table{Format: 1, Connections: map[string]connections.Connection{wsName: {
		Driver: "google-workspace", Hosts: []string{gmailHost, googleOAuth, calendarHost},
		Server: "https://" + calendarHost, EndUser: true,
		Env: []connections.EnvKey{
			{Setting: hsClientID, Key: "GOOGLE_WORKSPACE_CLIENT_ID"},
			{Setting: hsClientSecret, Key: "GOOGLE_WORKSPACE_CLIENT_SECRET"},
		},
		SignIn: &connections.SignIn{
			Kind: connections.SignInPerson, Authorize: "https://" + googleAccount + "/o/oauth2/v2/auth",
			Token: "https://" + googleOAuth + "/token", Revoke: "https://" + googleOAuth + "/revoke",
			RevokeMethod: http.MethodPost,
			Scopes:       []string{wsScopes + "gmail.readonly", wsScopes + "gmail.send", wsScopes + "calendar.events"},
		},
	}}}
}

func workspaceEnv(key string) string {
	return map[string]string{
		"GOOGLE_WORKSPACE_CLIENT_ID": wsClientID, "GOOGLE_WORKSPACE_CLIENT_SECRET": "fixture-client-secret",
	}[key]
}

// personRig is what a person sign-in proof differs in: the connection, its built tools, the API and OAuth hosts and
// the fixture addresses the fence resolves them to.
type personRig struct {
	name    string
	tools   string
	table   *connections.Table
	env     func(string) string
	api     map[string]string
	oauth   [2]string
	tokenIP string
}

func workspaceRig() personRig {
	return personRig{
		name: wsName, tools: "testdata/google-workspace-tools.json", table: workspaceTable(), env: workspaceEnv,
		api:   map[string]string{gmailHost: "203.0.113.50", calendarHost: "203.0.113.51"},
		oauth: [2]string{googleOAuth, googleAccount}, tokenIP: "203.0.113.52",
	}
}

func newWorkspace(t *testing.T) *workspace {
	t.Helper()
	return newPersonRig(t, workspaceRig())
}

func newPersonRig(t *testing.T, rig personRig) *workspace {
	t.Helper()
	tools, err := connections.LoadTools(rig.tools)
	if err != nil {
		t.Fatal(err)
	}
	resolver, hosts := vendortest.NewResolver(), []string{}
	for host, address := range rig.api {
		resolver.Answer(host, address)
		hosts = append(hosts, host)
	}
	w := &workspace{
		t: t, rig: rig, api: vendortest.New(hosts...), oauth: vendortest.NewOAuth(rig.oauth[0], rig.oauth[1]),
		logs: &bytes.Buffer{}, now: time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC), access: map[string]string{},
	}
	t.Cleanup(w.api.Close)
	t.Cleanup(w.oauth.Close)
	w.oauth.Set(func(s *vendortest.OAuthScript) { s.ExpiresIn = 3600 })
	w.tokens = w.signInService(rig.table)
	w.executor = &connector.Executor{Tools: tools, Now: func() time.Time { return w.now }, Source: connector.Source{
		Table: rig.table, Env: rig.env, Logger: slog.New(slog.NewTextHandler(w.logs, nil)), Tokens: w.tokens,
		Fence: connections.Fence{Resolver: resolver, Dial: w.api.Dial, Roots: w.api.Roots()},
	}, Sleep: func(_ context.Context, wait time.Duration) error {
		w.waits = append(w.waits, wait)
		return nil
	}}
	w.signIn(wsAnn, "")
	w.signIn(wsBob, "")
	return w
}

func (w *workspace) signInService(table *connections.Table) *signin.Service {
	w.t.Helper()
	fence := connections.Fence{
		Resolver: vendortest.NewResolver().Answer(w.rig.oauth[0], w.rig.tokenIP), Dial: w.oauth.Dial,
		Roots: w.oauth.Roots(),
	}
	tokens, err := signin.New(signin.Config{
		Table: table, Store: storememory.NewSignIns(), Key: memorytest.Derive(w.t, bytes.Repeat([]byte{7}, 32)).SignIn,
		Env: w.rig.env, Public: wsGuard + "/", Record: func(event signin.Event) { w.events = append(w.events, event) },
		Network: func(name string) http.RoundTripper { return table.Network(name, fence, 1<<20) },
		Now:     func() time.Time { return w.now },
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return tokens
}

// signIn plays one person at Google: the guard's link, the authorize address, the approval, and back. It gives the
// outcome kind, and keeps the person's access token when they are signed in.
func (w *workspace) signIn(person, extra string) signin.Outcome {
	w.t.Helper()
	link, err := w.tokens.MintLink(w.rig.name, memory.DefaultTenant, subjectOf(person))
	if err != nil {
		w.t.Fatal(err)
	}
	address, err := w.tokens.Start(strings.TrimPrefix(link, wsGuard+signin.StartPath+"?link="))
	if err != nil {
		w.t.Fatal(err)
	}
	authorize, _ := url.Parse(address)
	authorize.Path = "/authorize"
	client := &http.Client{
		Transport:     w.oauth.Transport(),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet,
		authorize.String()+"&account="+person+extra, nil)
	response, err := client.Do(request)
	if err != nil {
		w.t.Fatal(err)
	}
	_ = response.Body.Close()
	back, _ := url.Parse(response.Header.Get("Location"))
	got := w.tokens.Back(context.Background(), back.Query())
	if held := w.tokens.Secrets(w.rig.name, memory.DefaultTenant, subjectOf(person)); len(held) > 0 {
		w.access[person] = held[0]
	}
	return got
}

func subjectOf(person string) string {
	return events.Actor{Kind: events.ActorKey, Name: person}.Subject()
}

func (w *workspace) call(person, grant string, input map[string]any) (any, error) {
	w.t.Helper()
	tool, ok := w.executor.Tools.Find(w.rig.name + "/" + grant)
	if !ok {
		w.t.Fatalf("%s is not among the built tools", grant)
	}
	ctx := connector.WithActor(connector.WithOperation(context.Background(), wsOperation),
		events.Actor{Kind: events.ActorKey, Name: person})
	return w.executor.Run(ctx, tool, input)
}
