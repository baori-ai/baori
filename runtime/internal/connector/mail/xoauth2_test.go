package mail_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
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
	firstToken   = "planted-access-1-yA9"
	renewedToken = "planted-access-2-qT4"
	refreshValue = "planted-refresh-0-Lm2"
	gmail        = "gmail"
	microsoft    = "microsoft365"
	searchTool   = "search-mail"
	sendTool     = "send-mail"
)

// custody is the guard's token custody as a test holds it: the first token, one renewal, and a refusal sentence.
type custody struct {
	mu      sync.Mutex
	renewed []string
	refused int
	fail    error
}

func (c *custody) Token(context.Context, string, string, string) (string, error) {
	return firstToken, nil
}

func (c *custody) Renew(_ context.Context, _, _, _, used string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.renewed = append(c.renewed, used)
	return renewedToken, c.fail
}

func (c *custody) Refuse(connection, _, _ string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refused++
	return errors.New("connection " + connection + " needs ada to sign in again: open https://guard.example/s/1")
}

func (c *custody) Secrets(string, string, string) []string { return nil }

func hostedRig(t *testing.T, provider string, script vendortest.MailScript, tokens connector.Tokens) *rig {
	t.Helper()
	declared := endpoints(script.SMTP, script.IMAP)
	declared.Provider = provider
	r := newRig(t, declared, script)
	held := r.table.Connections[connection]
	held.Env = []connections.EnvKey{{Setting: "clientId", Key: "MAIL_ID"}, {Setting: "clientSecret", Key: "MAIL_SECRET"}}
	held.SignIn = &connections.SignIn{
		Kind: connections.SignInPerson, Token: "https://" + mailHost + "/token", Scopes: []string{"mail"},
	}
	held.EndUser = true
	r.table.Connections[connection] = held
	r.exec.Source.Tokens = tokens
	return r
}

func secretFree(t *testing.T, r *rig, said ...any) {
	t.Helper()
	text := r.logs.String()
	for _, one := range said {
		text += stringOf(one)
	}
	for _, token := range []string{firstToken, renewedToken, refreshValue} {
		encoded := base64.StdEncoding.EncodeToString([]byte("user=" + fixedFrom + "\x01auth=Bearer " + token + "\x01\x01"))
		if strings.Contains(text, token) || strings.Contains(text, encoded) || strings.Contains(text, encoded[:24]) {
			t.Fatalf("a planted token or its XOAUTH2 string leaked: %q", text)
		}
	}
	for _, protocol := range []string{"AUTHENTICATE", "XOAUTH2", "AUTH ", "334", "EHLO"} {
		if strings.Contains(r.logs.String(), protocol) {
			t.Fatalf("want no protocol debug output in the log, got %q", r.logs.String())
		}
	}
}

func sendOne(r *rig) (any, error) {
	return r.run(sendTool, map[string]any{"to": []any{adaAddress}, subjectField: "Quote", fieldBody: "Attached."})
}

func xoauthed(t *testing.T, provider string, r *rig) {
	t.Helper()
	auths := r.fixture.Auths()
	if len(auths) != 2 || len(r.fixture.Deliveries()) != 1 {
		t.Fatalf("%s: want one SMTP and one IMAP sign-in and one delivery, got %+v", provider, auths)
	}
	for _, auth := range auths {
		if auth.Mechanism != "XOAUTH2" || !auth.TLS || auth.Username != fixedFrom || auth.Password != firstToken {
			t.Fatalf("%s: want XOAUTH2 with the token after TLS as the fixed sender, got %+v", provider, auth)
		}
	}
}

func TestTD01M7HQ1AAC50GmailAndMicrosoft365SignInWithXOAUTH2OnlyAfterTLS(t *testing.T) {
	scripts := map[string]vendortest.MailScript{
		gmail:     {SMTP: vendortest.MailImplicit, IMAP: vendortest.MailImplicit, Tokens: []string{firstToken}},
		microsoft: {SMTP: vendortest.MailStartTLS, IMAP: vendortest.MailImplicit, Tokens: []string{firstToken}},
	}
	for provider, script := range scripts {
		r := hostedRig(t, provider, script, &custody{})
		storeTwo(r.fixture)
		sent, err := sendOne(r)
		if err != nil {
			t.Fatalf("%s: send: %v", provider, err)
		}
		listed, err := r.run(searchTool, map[string]any{fromField: adaAddress})
		if err != nil {
			t.Fatalf("%s: search: %v", provider, err)
		}
		xoauthed(t, provider, r)
		secretFree(t, r, sent, listed)
	}
}

func TestTD01M7HQ1AAC50ATokenIsNeverSentWhenTLSDoesNotComplete(t *testing.T) {
	script := vendortest.MailScript{
		SMTP: vendortest.MailStartTLS, IMAP: vendortest.MailStartTLS, FailStartTLS: true, Tokens: []string{firstToken},
	}
	r := hostedRig(t, microsoft, script, &custody{})
	_, sendErr := sendOne(r)
	_, readErr := r.run(searchTool, map[string]any{})
	if sendErr == nil || readErr == nil || len(r.fixture.Auths()) != 0 {
		t.Fatalf("want both refused with no sign-in sent, got %v, %v and %+v", sendErr, readErr, r.fixture.Auths())
	}
	r = hostedRig(t, gmail, vendortest.MailScript{SMTP: vendortest.MailImplicit, IMAP: vendortest.MailImplicit}, nil)
	_, err := sendOne(r)
	if !errors.Is(err, connector.ErrSignIn) && !strings.Contains(stringOf(err), "holds no sign-ins") {
		t.Fatalf("want a guard with no custody refused, got %v", err)
	}
}

func TestTD01M7HQ1AAC51AnExpiredTokenIsRenewedOnceAndSentOnceMoreOnSMTPAndIMAP(t *testing.T) {
	for _, provider := range []string{gmail, microsoft} {
		script := vendortest.MailScript{
			SMTP: vendortest.MailImplicit, IMAP: vendortest.MailImplicit, Tokens: []string{renewedToken},
		}
		held := &custody{}
		r := hostedRig(t, provider, script, held)
		storeTwo(r.fixture)
		sent, err := sendOne(r)
		if err != nil {
			t.Fatalf("%s: want the renewed token to send, got %v", provider, err)
		}
		listed, err := r.run(searchTool, map[string]any{})
		if err != nil {
			t.Fatalf("%s: want the renewed token to read, got %v", provider, err)
		}
		tokens := []string{}
		for _, auth := range r.fixture.Auths() {
			tokens = append(tokens, auth.Protocol+":"+auth.Password)
		}
		want := "smtp:" + firstToken + " smtp:" + renewedToken + " imap:" + firstToken + " imap:" + renewedToken
		if strings.Join(tokens, " ") != want || len(held.renewed) != 2 || held.refused != 0 {
			t.Fatalf("%s: want one renewal and one retry on each, got %v and %v", provider, tokens, held.renewed)
		}
		secretFree(t, r, sent, listed)
	}
}

func TestTD01M7HQ1AAC51ATokenRefusedAfterItsRenewalIsASignInSentenceAndNoThirdTry(t *testing.T) {
	held := &custody{}
	r := hostedRig(t, gmail, vendortest.MailScript{SMTP: vendortest.MailImplicit, IMAP: vendortest.MailImplicit}, held)
	_, sendErr := sendOne(r)
	_, readErr := r.run(searchTool, map[string]any{})
	for _, err := range []error{sendErr, readErr} {
		if !strings.Contains(stringOf(err), "needs ada to sign in again") {
			t.Fatalf("want custody's sign-in sentence, got %v", err)
		}
	}
	if len(r.fixture.Auths()) != 4 || len(held.renewed) != 2 || held.refused != 2 || len(r.fixture.Deliveries()) != 0 {
		t.Fatalf("want two tries on each and nothing sent, got %d sign-ins", len(r.fixture.Auths()))
	}
	held.fail = errors.New("the sign-in was withdrawn")
	_, err := sendOne(r)
	if !strings.Contains(stringOf(err), "withdrawn") {
		t.Fatalf("want a failed renewal named, got %v", err)
	}
	_, err = r.run(searchTool, map[string]any{})
	if !strings.Contains(stringOf(err), "withdrawn") {
		t.Fatalf("want a failed renewal named on IMAP, got %v", err)
	}
	secretFree(t, r, sendErr, readErr, err)
}

func TestTD01M7HQ1AAC51AMicrosoft365TenantWithSMTPAuthOffIsNamedAsATenantSetting(t *testing.T) {
	script := vendortest.MailScript{
		SMTP: vendortest.MailStartTLS, IMAP: vendortest.MailImplicit, TenantAuthOff: true, Tokens: []string{firstToken},
	}
	held := &custody{}
	r := hostedRig(t, microsoft, script, held)
	_, err := sendOne(r)
	said := stringOf(err)
	if !strings.Contains(said, "tenant setting") || !strings.Contains(said, "SmtpClientAuthenticationDisabled") ||
		len(held.renewed) != 0 || len(r.fixture.Deliveries()) != 0 {
		t.Fatalf("want the tenant setting named with no renewal, got %q", said)
	}
	secretFree(t, r, err)
}

// vendor answers the token address: the first refresh gives the first token, and any later one is refused as a
// revoked grant.
type vendor struct {
	mu    sync.Mutex
	asked int
}

func (v *vendor) RoundTrip(*http.Request) (*http.Response, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.asked++
	body, status := `{"access_token":"`+firstToken+`","refresh_token":"`+refreshValue+`","expires_in":3600,`+
		`"token_type":"Bearer","scope":"mail"}`, http.StatusOK
	if v.asked > 1 {
		body, status = `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`, 400
	}
	return &http.Response{
		StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(body)),
	}, nil
}

func TestTD01M7HQ1AAC51ARevokedGrantShowsInDoctorAsNeedingSignIn(t *testing.T) {
	script := vendortest.MailScript{SMTP: vendortest.MailImplicit, IMAP: vendortest.MailImplicit}
	r := hostedRig(t, gmail, script, nil)
	env := map[string]string{"MAIL_ID": "client-id", "MAIL_SECRET": "planted-client-secret"}
	tokenAddress := &vendor{}
	service, err := signin.New(signin.Config{
		Table: r.table, Store: storememory.NewSignIns(), Key: memorytest.Derive(t, bytes.Repeat([]byte{5}, 32)).SignIn,
		Env:     func(key string) string { return env[key] },
		Network: func(string) http.RoundTripper { return tokenAddress },
		Public:  "https://guard.example/", Now: func() time.Time { return time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatal(err)
	}
	ada := events.Actor{Kind: events.ActorKey, Name: "ada"}
	if err := service.Keep(connection, memory.DefaultTenant, ada.Subject(), refreshValue); err != nil {
		t.Fatal(err)
	}
	r.exec.Source.Tokens = service
	ctx, cancel := context.WithTimeout(connector.WithActor(context.Background(), ada), 5*time.Second)
	defer cancel()
	_, err = r.exec.Run(ctx, r.tools.Tools[connection+"/"+searchTool], map[string]any{})
	if !strings.Contains(stringOf(err), "to sign in again") {
		t.Fatalf("want the revoked grant to ask for a new sign-in, got %v", err)
	}
	if state := service.StateOf(connection, memory.DefaultTenant, ada.Subject()); state.State != signin.StateNeeds {
		t.Fatalf("want doctor to show the sign-in needed, got %+v", state)
	}
	secretFree(t, r, err)
}
