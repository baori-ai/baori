package connector

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

func signedTable(address, token string, signIn *connections.SignIn, hosts ...string) *connections.Table {
	table := tableOf(address, hosts...)
	connection := table.Connections[tracker]
	connection.SignIn = signIn
	connection.Env = []connections.EnvKey{{Setting: "key", Key: tokenKey}}
	if signIn.Kind == connections.SignInClientCredentials {
		connection.Env = []connections.EnvKey{
			{Setting: "tenant", Key: "T"},
			{Setting: "clientId", Key: "C"},
			{Setting: "clientSecret", Key: "S"},
		}
		signIn.Token = token
	}
	table.Connections[tracker] = connection
	return table
}

// AC-19: an MCP-backed package that signs in gets its credential from its sign-in, in the header it declares.
func TestAC19AnMCPPackageWithASignInSendsItsKeyOnlyAsItsSignInDeclares(t *testing.T) {
	s := newServer(t)
	declared := &connections.SignIn{Kind: connections.SignInKey, Header: "X-Vendor-Key"}
	built, err := NewClient(Source{
		Fence: testFence(), Table: signedTable(s.address, "", declared, "localhost"),
		Env: envOf(map[string]string{tokenKey: fakeToken}),
	}, tracker)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := built.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, header := range s.headers {
		if header.Get("X-Vendor-Key") != fakeToken || header.Get("Authorization") != "" {
			t.Fatalf("headers %v: want the key in X-Vendor-Key only", header)
		}
	}
}

// AC-19: a minted token is asked for only on a declared host; a token address outside the hosts is never reached.
func TestAC19AnMCPPackageTokenIsNeverAskedForOffItsHosts(t *testing.T) {
	s := newServer(t)
	asked := 0
	far := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		_, _ = w.Write([]byte(`{"access_token":"minted","expires_in":3600}`))
	}))
	defer far.Close()
	declared := &connections.SignIn{Kind: connections.SignInClientCredentials, Scope: "x"}
	env := envOf(map[string]string{"T": "t", "C": "c", "S": "client-secret"})
	built, err := NewClient(Source{Fence: testFence(), Table: signedTable(s.address, far.URL+"/token", declared,
		"localhost"), Env: env}, tracker)
	if err != nil {
		t.Fatal(err)
	}
	_, err = built.List(context.Background())
	if err == nil || asked != 0 {
		t.Fatalf("err %v, token address asked %d times: want a refusal and no request", err, asked)
	}
	if strings.Contains(err.Error(), "client-secret") {
		t.Fatalf("error %q holds the client secret", err)
	}
}

// AC-19: a sign-in whose settings are not set is named before any request.
func TestAC19AnMCPPackageSignInWithNoKeyIsNamed(t *testing.T) {
	s := newServer(t)
	declared := &connections.SignIn{Kind: connections.SignInKey}
	_, err := NewClient(Source{
		Fence: testFence(), Table: signedTable(s.address, "", declared, "localhost"),
		Env: envOf(map[string]string{}),
	}, tracker)
	if err == nil || !strings.Contains(err.Error(), tokenKey) {
		t.Fatalf("err %v: want the key named", err)
	}
}
