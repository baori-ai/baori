package connector_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
)

const (
	jsonType     = "application/json"
	contentType  = "Content-Type"
	driveName    = "drive"
	secretKey    = "DRIVE_CLIENT_SECRET"
	fileField    = "fileId"
	refreshValue = "refresh-canary-7f3a"
	secretValue  = "client-secret-canary-91b"
	mintedValue  = "minted-access-canary-55c"
)

type reply struct {
	status  int
	headers map[string]string
	body    string
}

type recorder struct {
	mu      sync.Mutex
	sent    []*http.Request
	bodies  []string
	replies func(request *http.Request, n int) reply
}

func (r *recorder) Do(request *http.Request) (*http.Response, error) {
	r.mu.Lock()
	n := len(r.sent)
	r.sent = append(r.sent, request)
	sent := ""
	if request.Body != nil {
		read, _ := io.ReadAll(request.Body)
		sent = string(read)
	}
	r.bodies = append(r.bodies, sent)
	r.mu.Unlock()
	answer := r.replies(request, n)
	if answer.status == 0 {
		return nil, errors.New("no answer")
	}
	header := http.Header{}
	for name, value := range answer.headers {
		header.Set(name, value)
	}
	body := io.NopCloser(strings.NewReader(answer.body))
	return &http.Response{StatusCode: answer.status, Header: header, Body: body}, nil
}

func tokenReply(request *http.Request) (reply, bool) {
	if !strings.Contains(request.URL.Path, "token") {
		return reply{}, false
	}
	return reply{
		status: 200, headers: map[string]string{contentType: jsonType},
		body: `{"access_token":"` + mintedValue + `","expires_in":3600}`,
	}, true
}

func driveTable(signIn connections.SignIn) *connections.Table {
	return &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		"drive": {
			Driver: "google-drive", Settings: map[string]any{},
			Env: []connections.EnvKey{
				{Setting: "clientId", Key: "DRIVE_CLIENT_ID"},
				{Setting: "clientSecret", Key: secretKey},
				{Setting: "refreshToken", Key: "DRIVE_REFRESH_TOKEN"},
			},
			Hosts:  []string{"oauth2.example", "files.example", "download.example"},
			SignIn: &signIn,
			Source: &connections.Source{
				Server: "https://files.example",
				Changes: connections.SourceChanges{
					Tool: "list-files", Marker: "pageToken", Next: "next", Items: "files", ID: "id", Deleted: "trashed",
				},
				Read: connections.SourceRead{Tool: "read-file", ID: fileField},
			},
		},
	}}
}

func personSignIn() connections.SignIn {
	return connections.SignIn{ //nolint:gosec // a test address, not a credential
		Kind: connections.SignInPerson, Authorize: "https://oauth2.example/auth", Token: "https://oauth2.example/token",
		Scopes: []string{"files.read"},
	}
}

func driveTools() *connections.Tools {
	open := json.RawMessage(`{"type":"object"}`)
	tool := func(access, method, path string) connections.Tool {
		return connections.Tool{
			Connection: driveName, Source: connections.SourcePackage, Access: access, Input: open, Output: open,
			Method: method, Path: path,
		}
	}
	return &connections.Tools{Format: 1, Tools: map[string]connections.Tool{
		"drive/list-files": tool("read", http.MethodGet, "/files"),
		"drive/read-file":  tool("read", http.MethodGet, "/files/{fileId}"),
		"drive/share-file": tool("write", http.MethodPost, "/files/{fileId}/share"),
	}}
}

func env(key string) string {
	return map[string]string{
		"DRIVE_CLIENT_ID": "client-id", secretKey: secretValue, "DRIVE_REFRESH_TOKEN": refreshValue,
	}[key]
}

func executor(doer *recorder) *connector.Executor {
	return &connector.Executor{
		Source: connector.Source{Table: driveTable(personSignIn()), Env: env}, Tools: driveTools(),
		Doer:  func(string) connector.Doer { return doer },
		Sleep: func(context.Context, time.Duration) error { return nil },
	}
}

func TestAC53TheGuardRenewsAPersonsTokenFromTheRefreshTokenItAloneHoldsAndHidesIt(t *testing.T) {
	doer := &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		return reply{
			status: 200, headers: map[string]string{contentType: jsonType},
			body: `{"files":[],"next":"m","echo":"` + mintedValue + `"}`,
		}
	}}
	calls := executor(doer)
	for range 2 {
		output, err := calls.Call(context.Background(), "drive/list-files", map[string]any{})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(mustJSON(t, output), mintedValue) {
			t.Fatal("the minted token came back in an answer")
		}
	}
	if len(doer.sent) != 3 || !strings.Contains(doer.bodies[0], "grant_type=refresh_token") ||
		!strings.Contains(doer.bodies[0], "refresh_token="+refreshValue) {
		t.Fatalf("want one token renewal then two calls, got %d sends: %v", len(doer.sent), doer.bodies)
	}
	if got := doer.sent[1].Header.Get("Authorization"); got != "Bearer "+mintedValue {
		t.Fatalf("the call was not signed with the minted token: %q", got)
	}
}

func TestAC53AnExpiredTokenIsRenewedBeforeItsExpiry(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	doer := &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		return reply{status: 200, headers: map[string]string{contentType: jsonType}, body: `{}`}
	}}
	calls := executor(doer)
	calls.Now = func() time.Time { return now }
	_, _ = calls.Call(context.Background(), "drive/list-files", map[string]any{})
	now = now.Add(59*time.Minute + 30*time.Second)
	_, _ = calls.Call(context.Background(), "drive/list-files", map[string]any{})
	renewals := 0
	for _, request := range doer.sent {
		if strings.Contains(request.URL.Path, "token") {
			renewals++
		}
	}
	if renewals != 2 {
		t.Fatalf("want the token renewed again within a minute of its expiry, got %d renewals", renewals)
	}
}

func TestAC10ARevokedSignInStopsTheSourceNamingTheConnectionAndNoSecret(t *testing.T) {
	doer := &recorder{replies: func(*http.Request, int) reply {
		return reply{status: 400, body: `{"error":"invalid_grant","detail":"` + refreshValue + `"}`}
	}}
	_, err := executor(doer).Call(context.Background(), "drive/list-files", map[string]any{})
	if !errors.Is(err, connector.ErrSignIn) && !strings.Contains(err.Error(), "refused a token") {
		t.Fatalf("want a refused sign-in, got %v", err)
	}
	for _, canary := range []string{refreshValue, secretValue, mintedValue} {
		if strings.Contains(err.Error(), canary) {
			t.Fatalf("the sentence holds a secret: %v", err)
		}
	}
	if !strings.Contains(err.Error(), ".baori/connections.json") {
		t.Fatalf("the sentence does not name where the connection is: %v", err)
	}
}

func TestAC34ARateLimitedSourceIsWaitedForAsToldAndRetriedABoundedNumberOfTimes(t *testing.T) {
	var waits []time.Duration
	doer := &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		return reply{status: 429, headers: map[string]string{retryHeader: "7"}}
	}}
	calls := executor(doer)
	calls.Sleep = func(_ context.Context, wait time.Duration) error {
		waits = append(waits, wait)
		return nil
	}
	_, err := calls.Call(context.Background(), "drive/list-files", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("want a rate-limited failure after the retries, got %v", err)
	}
	if len(waits) != 3 || waits[0] != 7*time.Second {
		t.Fatalf("want three waits of the seven seconds told, got %v", waits)
	}
	if tally := calls.Tally(); tally.Calls != 4 || tally.Retries != 3 || tally.Waits != 4 {
		t.Fatalf("want counts of four calls, three retries and four waits, got %+v", tally)
	}
}

func TestAC34ACallThatDoesNotAnswerStopsAtItsTimeout(t *testing.T) {
	doer := &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		<-request.Context().Done()
		return reply{}
	}}
	calls := executor(doer)
	calls.Timeout, calls.Retries = 10*time.Millisecond, 1
	started := time.Now()
	_, err := calls.Call(context.Background(), "drive/list-files", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "took longer than") || time.Since(started) > 5*time.Second {
		t.Fatalf("want the call stopped at its timeout, got %v", err)
	}
	if calls.Tally().Timeouts != 2 {
		t.Fatalf("want two timeouts counted, got %+v", calls.Tally())
	}
}

func TestFR18ARedirectToADeclaredHostIsFollowedWithoutTheCredential(t *testing.T) {
	doer := &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		if request.URL.Host == "files.example" {
			return reply{status: 302, headers: map[string]string{locationHeader: "https://download.example/blob/1"}}
		}
		return reply{status: 200, headers: map[string]string{contentType: "text/markdown"}, body: "# Returns\n"}
	}}
	output, err := executor(doer).Call(context.Background(), "drive/read-file", map[string]any{fileField: "a b"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := output.(map[string]any)
	if got[connector.FieldContent] != "# Returns\n" || got[connector.FieldMediaType] != "text/markdown" {
		t.Fatalf("want the text and its media type, got %v", got)
	}
	if doer.sent[1].URL.Path != "/files/a b" || doer.sent[2].Header.Get("Authorization") != "" {
		t.Fatalf("want the path filled and the download sent with no credential")
	}
}

func TestFR18ARedirectOutsideTheDeclaredHostsIsRefused(t *testing.T) {
	doer := &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		return reply{status: 302, headers: map[string]string{locationHeader: "https://evil.example/x"}}
	}}
	calls := executor(doer)
	calls.Retries = 3
	_, err := calls.Call(context.Background(), "drive/read-file", map[string]any{fileField: "1"})
	if !errors.Is(err, connections.ErrHostRefused) && (err == nil || !strings.Contains(err.Error(), "may reach only")) {
		t.Fatalf("want the redirect refused, got %v", err)
	}
	for _, request := range doer.sent {
		if request.URL.Host == "evil.example" {
			t.Fatal("a request left for a host the connection does not declare")
		}
	}
	if sentTo(doer, "files.example") != 1 {
		t.Fatalf("a refused redirect was retried: %d calls to the source", sentTo(doer, "files.example"))
	}
}

func sentTo(doer *recorder, host string) int {
	count := 0
	for _, request := range doer.sent {
		if request.URL.Host == host {
			count++
		}
	}
	return count
}

func TestFR18EveryOtherPackageToolIsRefusedBeforeAnyKeyIsRead(t *testing.T) {
	doer := &recorder{replies: func(*http.Request, int) reply { return reply{status: 200} }}
	calls := executor(doer)
	calls.Source.Env = func(string) string { t.Fatal("a key was read"); return "" }
	for _, grant := range []string{"drive/share-file", "drive/unknown"} {
		if _, err := calls.Call(context.Background(), grant, map[string]any{}); !errors.Is(err, connector.ErrNotSource) {
			t.Fatalf("want %s refused, got %v", grant, err)
		}
	}
	if len(doer.sent) != 0 {
		t.Fatal("a refused tool reached the network")
	}
}

func TestFR21AClientCredentialsTokenIsAskedForTheTenantAndAKeyIsSentAsItIs(t *testing.T) {
	table := driveTable(connections.SignIn{ //nolint:gosec // a test address, not a credential
		Kind:  connections.SignInClientCredentials,
		Token: "https://oauth2.example/{tenant}/token", Scope: "all/.default",
	})
	connection := table.Connections[driveName]
	connection.Env = append(connection.Env, connections.EnvKey{Setting: "tenant", Key: "DRIVE_TENANT"})
	table.Connections[driveName] = connection
	doer := &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		return reply{status: 200, headers: map[string]string{contentType: jsonType}, body: `{}`}
	}}
	calls := executor(doer)
	calls.Source = connector.Source{Table: table, Env: func(key string) string {
		if key == "DRIVE_TENANT" {
			return "contoso"
		}
		return env(key)
	}}
	if _, err := calls.Call(context.Background(), "drive/list-files", map[string]any{"q": "x"}); err != nil {
		t.Fatal(err)
	}
	if doer.sent[0].URL.Path != "/contoso/token" || !strings.Contains(doer.bodies[0], "grant_type=client_credentials") ||
		doer.sent[1].URL.RawQuery != "q=x" {
		t.Fatalf("want the token asked for the tenant and the query sent, got %s %s", doer.sent[0].URL, doer.bodies[0])
	}
}

func TestFR21AKeyIsSentAsItIsInItsHeaderWithTheFixedHeaders(t *testing.T) {
	keyed := driveTable(connections.SignIn{Kind: connections.SignInKey, Header: "X-Key"})
	keyedConnection := keyed.Connections[driveName]
	keyedConnection.Env, keyedConnection.Headers = []connections.EnvKey{{Setting: "key", Key: secretKey}},
		map[string]string{"X-Version": "1"}
	keyed.Connections[driveName] = keyedConnection
	plain := &recorder{replies: func(*http.Request, int) reply {
		return reply{status: 200, headers: map[string]string{contentType: jsonType}, body: `{}`}
	}}
	calls := executor(plain)
	calls.Source = connector.Source{Table: keyed, Env: env}
	if _, err := calls.Call(context.Background(), "drive/list-files", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if plain.sent[0].Header.Get("X-Key") != secretValue || plain.sent[0].Header.Get("X-Version") != "1" {
		t.Fatal("want the key sent as it is in its header, with the fixed headers")
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
