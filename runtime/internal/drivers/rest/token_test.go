package rest_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

type fetcher struct {
	clock   *fakeClock
	fetched int
	fail    error
	empty   bool
}

func (f *fetcher) fetch(context.Context) (rest.Token, error) {
	f.fetched++
	if f.fail != nil {
		return rest.Token{}, f.fail
	}
	if f.empty {
		return rest.Token{}, nil
	}
	return rest.Token{Value: fmt.Sprintf("fake-token-%d", f.fetched), Expires: f.clock.Now().Add(time.Hour)}, nil
}

// @obligation AC-2
func TestAC2ATokenIsCachedUntilShortlyBeforeItExpires(t *testing.T) {
	clock := newClock()
	source := &fetcher{clock: clock}
	tokens := &rest.Tokens{Fetch: source.fetch, Clock: clock}
	first, _ := tokens.Value(context.Background())
	clock.now = clock.now.Add(50 * time.Minute)
	again, _ := tokens.Value(context.Background())
	clock.now = clock.now.Add(6 * time.Minute)
	fresh, err := tokens.Value(context.Background())
	if err != nil || first != "fake-token-1" || again != first || fresh != "fake-token-2" || source.fetched != 2 {
		t.Fatalf("got %q, %q, %q after %d fetches, %v", first, again, fresh, source.fetched, err)
	}
}

// @obligation AC-2
func TestAC2ACallRefused401SignsInAgainOnce(t *testing.T) {
	client, rec, clock := serve(t, answer{status: 401}, answer{status: 200, body: `{}`})
	source := &fetcher{clock: clock}
	client.Tokens = &rest.Tokens{Fetch: source.fetch, Clock: clock}
	if _, err := client.Do(context.Background(), get("/x")); err != nil {
		t.Fatal(err)
	}
	calls := rec.calls()
	if len(calls) != 2 || calls[1].header.Get("Authorization") != "Bearer fake-token-2" || source.fetched != 2 {
		t.Fatalf("sent %d calls after %d fetches", len(calls), source.fetched)
	}
}

func TestASecond401IsFinal(t *testing.T) {
	client, rec, _ := serve(t, answer{status: 401})
	client.Tokens = rest.Static(fakeToken)
	if _, err := client.Do(context.Background(), get("/x")); !rest.IsStatus(err, 401) || len(rec.calls()) != 2 {
		t.Fatalf("got %v after %d calls, want 401 after two", err, len(rec.calls()))
	}
}

func TestATokenThatCannotBeHadSendsNothing(t *testing.T) {
	cases := []struct {
		name   string
		tokens *rest.Tokens
	}{
		{"a failed sign-in", &rest.Tokens{Fetch: (&fetcher{fail: errors.New("refused")}).fetch}},
		{"an empty token", &rest.Tokens{Fetch: (&fetcher{empty: true}).fetch}},
		{"no way to sign in", &rest.Tokens{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, rec, _ := serve(t, answer{status: 200})
			client.Tokens = tc.tokens
			if _, err := client.Do(context.Background(), get("/x")); !errors.Is(err, rest.ErrSignIn) {
				t.Fatalf("got %v, want ErrSignIn", err)
			}
			if len(rec.calls()) != 0 {
				t.Fatalf("sent %d calls", len(rec.calls()))
			}
		})
	}
}

// @obligation AC-2
func TestAC2ATokenPrintsAndLogsAsRedacted(t *testing.T) {
	token := rest.Token{Value: fakeToken}
	var logged strings.Builder
	slog.New(slog.NewTextHandler(&logged, nil)).Info("token", slog.Any("token", token))
	for _, text := range []string{fmt.Sprint(token), fmt.Sprintf("%+v %#v", token, token), logged.String()} {
		if strings.Contains(text, fakeToken) {
			t.Fatalf("%q holds the token", text)
		}
	}
}

// @obligation AC-2
func TestAC2ATokenExchangeGivesTheAccessTokenAndItsExpiry(t *testing.T) {
	client, rec, clock := serve(t, answer{status: 200, body: `{"access_token":"` + fakeToken +
		`","expires_in":3600,"token_type":"Bearer"}`})
	form := url.Values{"grant_type": {"client_credentials"}, "client_secret": {sentSecret}}
	token, err := client.Exchange(context.Background(), "/tenant/oauth2/v2.0/token", form)
	if err != nil || token.Value != fakeToken || !token.Expires.Equal(clock.now.Add(time.Hour)) {
		t.Fatalf("got %v expiring %v, %v", token, token.Expires, err)
	}
	call := rec.calls()[0]
	if call.method != http.MethodPost || call.header.Get("Content-Type") != "application/x-www-form-urlencoded" ||
		!strings.Contains(call.body, "grant_type=client_credentials") {
		t.Fatalf("sent %+v", call)
	}
}

// @obligation AC-2
func TestAC2ARefusedTokenExchangeNamesOnlyTheOAuthCode(t *testing.T) {
	cases := []struct {
		name string
		ans  answer
		code string
	}{
		{"an OAuth refusal", answer{status: 401, body: `{"error":"invalid_client","error_description":"` +
			bodySecret + `"}`}, "invalid_client"},
		{"no access token", answer{status: 200, body: `{"token_type":"Bearer","note":"` + bodySecret + `"}`}, ""},
		{"another token type", answer{status: 200, body: `{"access_token":"x","token_type":"mac"}`}, ""},
		{"not JSON", answer{status: 200, body: bodySecret}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, _, _ := serve(t, tc.ans)
			form := url.Values{"client_secret": {sentSecret}}
			_, err := client.Exchange(context.Background(), "/token", form)
			if err == nil || strings.Contains(err.Error(), bodySecret) || strings.Contains(err.Error(), sentSecret) {
				t.Fatalf("got %v, want a refusal holding no secret", err)
			}
			if tc.code != "" && !rest.IsCode(err, tc.code) {
				t.Fatalf("got %v, want the code %s", err, tc.code)
			}
		})
	}
}

func TestATokenWithNoExpiryNeverExpires(t *testing.T) {
	client, _, _ := serve(t, answer{status: 200, body: `{"access_token":"` + fakeToken + `"}`})
	token, err := client.Exchange(context.Background(), "/token", url.Values{})
	if err != nil || !token.Expires.IsZero() {
		t.Fatalf("got %v expiring %v, %v", token, token.Expires, err)
	}
	tokens := rest.Static(fakeToken)
	tokens.Drop()
	if value, err := tokens.Value(context.Background()); err != nil || value != fakeToken {
		t.Fatalf("got %v", err)
	}
}
