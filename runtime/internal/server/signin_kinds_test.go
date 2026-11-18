package server_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	shopIssuer   = "https://login.shop.example"
	shopAudience = "baori-shop"
	guardAddress = "https://guard.shop.example"
	subClaim     = "sub"
	emailClaim   = "email"
	typeField    = "type"
)

const signedInRoutes = `{"entries":1,"routes":[` +
	`{"kind":"http","address":"/support/refunds","agent":"refund","file":"entries/agents.ts","group":"support",` +
	`"auth":{"kind":"user"},"public":false},` +
	`{"kind":"http","address":"/billing/refunds","agent":"refund","file":"entries/agents.ts","group":"billing",` +
	`"auth":{"kind":"user"},"public":false},` +
	`{"kind":"http","address":"/desk/refunds","agent":"refund","file":"entries/agents.ts","group":"support",` +
	`"auth":{"kind":"client"},"public":false},` +
	`{"kind":"mcp","address":"/mcp","agent":"refund","file":"entries/agents.ts","group":"support",` +
	`"auth":{"kind":"client"},"public":false}]}`

type signedSite struct {
	*site
	key *ecdsa.PrivateKey
}

// actorInput lets the refund plan take an input field named actor, so a call can try to name one.
func actorInput(t *testing.T, plans fs.FS) fstest.MapFS {
	t.Helper()
	data, err := fs.ReadFile(plans, "plan.json")
	if err != nil {
		t.Fatal(err)
	}
	var plan map[string]any
	if err := json.Unmarshal(data, &plan); err != nil {
		t.Fatal(err)
	}
	plan["input"].(map[string]any)["properties"].(map[string]any)["actor"] = map[string]any{typeField: "object"}
	changed, _ := json.Marshal(plan)
	return fstest.MapFS{refundFile: {Data: changed}}
}

func newSignedSite(t *testing.T) *signedSite {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "entries.json")
	if err := os.WriteFile(path, []byte(signedInRoutes), 0o600); err != nil {
		t.Fatal(err)
	}
	source := entries.NewSource(path)
	table, err := source.Read()
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
	verifier := &callers.Verifier{
		Issuers: []callers.Issuer{{
			Name: shopName, URL: shopIssuer, Audience: shopAudience, Person: subClaim, Kinds: []string{"user", "client"},
			Entries: []string{"support"},
		}},
		Keys: func(string) signing.KeyLookup {
			return func(string) (signing.JWK, error) { return signing.JWK{Public: key.Public()}, nil }
		},
		Resource: guardAddress,
	}
	s := newSiteWith(t, func(options *server.Options) {
		options.Entries = source
		options.Door = &door.Door{
			Keys: keys.NewStore(""), Limiter: door.NewLimiter(), Callers: verifier, Public: guardAddress,
		}
		plans := server.NewPlans(actorInput(t, os.DirFS("../../../packages/contract/examples/refund")),
			options.Engine.Check)
		if err := plans.Reload(); err != nil {
			t.Fatal(err)
		}
		options.Plans = plans
	})
	return &signedSite{site: s, key: key}
}

func (s *signedSite) token(change func(map[string]any)) string {
	s.t.Helper()
	claims := map[string]any{
		"iss": shopIssuer, "aud": shopAudience, subClaim: "00u-sara", "exp": time.Now().Add(time.Hour).Unix(),
		emailClaim: "team@shop.example",
	}
	if change != nil {
		change(claims)
	}
	token, err := signing.SignJWT(s.key, "k", claims)
	if err != nil {
		s.t.Fatal(err)
	}
	return token
}

func (s *signedSite) clientToken(change func(map[string]any)) string {
	return s.token(func(c map[string]any) {
		c["aud"], c["client_id"] = guardAddress, "desk-app"
		if change != nil {
			change(c)
		}
	})
}

func (s *signedSite) noRuns() {
	s.t.Helper()
	runs, err := s.store.Runs("")
	if err != nil || len(runs) != 0 {
		s.t.Errorf("got %d runs, %v, want none", len(runs), err)
	}
}

func TestTD01M6TWBPZVAc19UserTokenWrongSignatureAudienceExpiryRefusedAtTheEntry(t *testing.T) {
	s := newSignedSite(t)
	other := newSignedSite(t)
	refused := map[string]string{
		"wrong signature": other.token(nil),
		"wrong audience":  s.token(func(c map[string]any) { c["aud"] = "another-app" }),
		"wrong issuer":    s.token(func(c map[string]any) { c["iss"] = "https://elsewhere.example" }),
		"expired":         s.token(func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }),
		"future nbf":      s.token(func(c map[string]any) { c["nbf"] = time.Now().Add(time.Hour).Unix() }),
	}
	for name, token := range refused {
		got := s.call("/support/refunds", token, ticketInput())
		if got.status != http.StatusUnauthorized || got.body != s.call("/support/refunds", "", ticketInput()).body {
			t.Errorf("%s: got %d %s, want the one 401", name, got.status, got.body)
		}
	}
	s.noRuns()
}

func TestAC21AnIssuerForOneEntryIsRefusedAtAnotherAndFailedSignInsAreLimited(t *testing.T) {
	s := newSignedSite(t)
	good := s.token(nil)
	if got := s.call("/billing/refunds", good, ticketInput()); got.status != http.StatusUnauthorized {
		t.Fatalf("an issuer listed for support at billing: got %d", got.status)
	}
	for range 9 {
		s.call("/support/refunds", "not-a-token", ticketInput())
	}
	over := s.call("/support/refunds", good, ticketInput())
	if over.status != http.StatusTooManyRequests || over.header.Get("Retry-After") == "" {
		t.Fatalf("after ten failed sign-ins: got %d %s, want 429", over.status, over.body)
	}
	s.noRuns()
}

func TestTD01M6TWBPZVAc23InputFieldCannotNameActor(t *testing.T) {
	s := newSignedSite(t)
	input := `{"id":"1","subject":"s","body":"b","orderId":"1042","customerId":"c",` +
		`"actor":{"kind":"api-key","name":"ops"}}`
	got := s.call("/support/refunds", s.token(nil), input)
	if got.status != http.StatusAccepted {
		t.Fatalf("got %d %s", got.status, got.body)
	}
	s.engine.Wait()
	run, _, err := s.store.LoadRun(field(t, got.body, "runId"))
	if err != nil {
		t.Fatal(err)
	}
	if run.Actor != (events.Actor{Kind: events.ActorUser, Name: "shop#00u-sara"}) {
		t.Errorf("got the actor %+v, want the verified person", run.Actor)
	}
	seen := false
	for _, call := range s.stub.Calls() {
		raw := string(call.Raw)
		seen = seen || strings.Contains(raw, `"actor":{"kind":"user","name":"shop#00u-sara"}`)
		if strings.Contains(raw, `"actor":{"kind":"api-key"`) && !strings.Contains(raw, `"input"`) {
			t.Errorf("a worker call took the input's actor as the run's: %s", raw)
		}
	}
	if !seen {
		t.Error("no worker call saw the verified person as c.actor")
	}
}

func TestAC24ClientTokenWrongAudienceRefused(t *testing.T) {
	s := newSignedSite(t)
	pointer := `Bearer resource_metadata="` + guardAddress + callers.MetadataPath + `"`
	refused := map[string]string{
		"another resource": s.clientToken(func(c map[string]any) { c["aud"] = shopAudience }),
		"no token":         "",
		"expired":          s.clientToken(func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }),
		"no person":        s.clientToken(func(c map[string]any) { delete(c, subClaim) }),
	}
	for name, token := range refused {
		got := s.call("/desk/refunds", token, ticketInput())
		if got.status != http.StatusUnauthorized || got.header.Get("WWW-Authenticate") != pointer {
			t.Errorf("%s: got %d %v, want 401 pointing at the metadata", name, got.status, got.header)
		}
	}
	s.noRuns()
	token := s.clientToken(nil)
	got := s.call("/desk/refunds", token, ticketInput())
	if got.status != http.StatusAccepted {
		t.Fatalf("a good client token: got %d %s", got.status, got.body)
	}
	s.engine.Wait()
	run, _, err := s.store.LoadRun(field(t, got.body, "runId"))
	if err != nil || run.Actor != (events.Actor{Kind: "client", Name: "shop#00u-sara", Client: "desk-app"}) {
		t.Errorf("got %+v %v, want the client and its person", run.Actor, err)
	}
	status, body := s.do(http.MethodGet, callers.MetadataPath, "")
	if status != http.StatusOK || !strings.Contains(body, `"authorization_servers":["`+shopIssuer+`"]`) {
		t.Errorf("got the metadata %d %s", status, body)
	}
}

func TestAC25AClientTokenIsNeverSentOnToAConnectorOrKept(t *testing.T) {
	s := newSignedSite(t)
	token := s.clientToken(nil)
	got := s.call("/desk/refunds", token, ticketInput())
	if got.status != http.StatusAccepted {
		t.Fatalf("got %d %s", got.status, got.body)
	}
	s.engine.Wait()
	runID := field(t, got.body, "runId")
	tools := 0
	for _, call := range s.stub.Calls() {
		if call.Endpoint == "/fake" {
			tools++
		}
		if strings.Contains(string(call.Raw), token) || strings.Contains(string(call.Raw), "Bearer") {
			t.Errorf("a %s call to the worker carried the client's token", call.Endpoint)
		}
	}
	if tools == 0 {
		t.Fatal("the run called no connector tool, so nothing was proven")
	}
	stored, err := s.store.Events(runID, 0)
	encoded, _ := json.Marshal(stored)
	if err != nil || strings.Contains(string(encoded), token) {
		t.Errorf("the run's events hold the token (%v)", err)
	}
}

func TestAC24AnMCPClientIsPointedAtTheMetadataAndCallsWithItsToken(t *testing.T) {
	s := newSignedSite(t)
	request := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	listed := s.fetch(http.MethodPost, "/mcp", s.clientToken(nil), request)
	if !strings.Contains(listed.body, `"name":"refund"`) {
		t.Errorf("a client token did not list its tool: %s", listed.body)
	}
	if other := s.fetch(http.MethodPost, "/mcp", "not-a-token", request); strings.Contains(other.body, `"name":"refund"`) {
		t.Error("a bad token listed a client tool")
	}
	call := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"refund","arguments":` + ticketInput() + `}}`
	got := s.fetch(http.MethodPost, "/mcp", s.clientToken(nil), call)
	if got.status != http.StatusOK || !strings.Contains(got.body, "runId") {
		t.Errorf("a client call: got %d %s", got.status, got.body)
	}
}
