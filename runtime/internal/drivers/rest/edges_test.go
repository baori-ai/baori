package rest_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

func TestTheErrorCodeIsReadFromEachProvidersShape(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"azure", `{"error":{"code":"AuthorizationFailed","message":"m"}}`, "AuthorizationFailed"},
		{"google", `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"m"}}`, "PERMISSION_DENIED"},
		{"google without a status", `{"error":{"code":403}}`, "403"},
		{"digitalocean", `{"id":"forbidden","message":"m"}`, "forbidden"},
		{"oauth", `{"error":"invalid_grant"}`, "invalid_grant"},
		{"a code that is text", `{"error":{"code":"has spaces and ` + bodySecret + `"}}`, ""},
		{"not JSON", bodySecret, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, _, _ := serve(t, answer{status: 403, body: tc.body})
			_, err := client.Do(context.Background(), get("/x"))
			var refused *rest.Error
			if !errors.As(err, &refused) || refused.Code != tc.want || strings.Contains(err.Error(), bodySecret) {
				t.Fatalf("got %v, want the code %q", err, tc.want)
			}
		})
	}
}

func TestAnUnreadableRetryAfterFallsBackToTheBackoff(t *testing.T) {
	client, _, clock := serve(t, answer{status: 503, header: map[string]string{retryAfterKey: "soon"}},
		answer{status: 503, header: map[string]string{retryAfterKey: "-5"}}, answer{status: 200})
	if _, err := client.Do(context.Background(), get("/x")); err != nil {
		t.Fatal(err)
	}
	if got := clock.waits(); len(got) != 2 || got[0] != rest.DefaultBase || got[1] != 2*rest.DefaultBase {
		t.Fatalf("waited %v", got)
	}
}

func TestAnUnreachedServiceIsFinalAndNamesTheFix(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	base := server.URL
	server.Close()
	client := &rest.Client{Provider: provider, Base: base, Clock: newClock()}
	_, err := client.Do(context.Background(), get("/x"))
	var refused *rest.Error
	if !errors.As(err, &refused) || !refused.Network || rest.Retried(err) || !strings.Contains(err.Error(), "network") {
		t.Fatalf("got %v, want a final network refusal", err)
	}
}

func TestARefusalWithNoCodeNamesItsStatus(t *testing.T) {
	client, _, _ := serve(t, answer{status: 418})
	if _, err := client.Do(context.Background(), get("/x")); err == nil || !strings.HasSuffix(err.Error(), "418") {
		t.Fatalf("got %v", err)
	}
}

func TestACutWaitStopsRetrying(t *testing.T) {
	client, rec, clock := serve(t, answer{status: 500})
	clock.refuse = true
	if _, err := client.Do(context.Background(), get("/x")); !rest.IsStatus(err, 500) || len(rec.calls()) != 1 {
		t.Fatalf("got %v after %d calls", err, len(rec.calls()))
	}
}

func TestARequestThatCannotBeBuiltIsNeverSent(t *testing.T) {
	cases := []struct {
		name    string
		base    string
		request rest.Request
	}{
		{"an unreadable base", "::", get("/x")},
		{"an unreadable absolute address", "", get("http://[::1")},
		{"a body that is not JSON", "", rest.Request{Method: http.MethodPost, Path: "/x", JSON: make(chan int)}},
		{"a method that is not one", "", rest.Request{Method: "NOT A METHOD", Path: "/x"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, rec, _ := serve(t, answer{status: 200})
			if tc.base != "" {
				client.Base = tc.base
			}
			if _, err := client.Do(context.Background(), tc.request); err == nil || len(rec.calls()) != 0 {
				t.Fatalf("got %v after %d calls", err, len(rec.calls()))
			}
		})
	}
}

func TestOnlyLocalAddressesAreLocal(t *testing.T) {
	cases := map[string]bool{
		"http://localhost:8080": true, "https://127.0.0.1": true, "http://[::1]:9": true,
		"http://[::ffff:127.0.0.1]:9": true, "https://management.azure.com": false, "ftp://localhost": false,
		"http://10.0.0.1": false, "::": false,
	}
	for address, want := range cases {
		if got := rest.Local(address); got != want {
			t.Errorf("Local(%q) = %v, want %v", address, got, want)
		}
	}
}

func TestPagesFollowEachNextLinkOnTheProvidersHost(t *testing.T) {
	client, rec, _ := serve(t, answer{status: 200, body: `{"next":"/p2"}`}, answer{status: 200, body: `{"next":""}`})
	headers := http.Header{"X-Page": {"1"}}
	read := 0
	err := client.Pages(context.Background(), rest.Request{Method: http.MethodGet, Path: "/p1", Header: headers},
		func(page rest.Answer) (*rest.Request, error) {
			read++
			var body struct {
				Next string `json:"next"`
			}
			if err := page.Decode(&body); err != nil || body.Next == "" {
				return nil, err
			}
			next := get(client.Base + body.Next)
			return &next, nil
		})
	if err != nil || read != 2 || rec.calls()[1].path != "/p2" || rec.calls()[0].header.Get("X-Page") != "1" {
		t.Fatalf("got %v after %d pages", err, read)
	}
}

func TestPagesStopAtTheLimitAndAtARefusal(t *testing.T) {
	client, rec, _ := serve(t, answer{status: 200})
	count := 0
	err := client.Pages(context.Background(), get("/p"), func(rest.Answer) (*rest.Request, error) {
		count++
		next := get("/p?n=" + strconv.Itoa(count))
		return &next, nil
	})
	if !errors.Is(err, rest.ErrPageLimit) || len(rec.calls()) != rest.PageLimit {
		t.Fatalf("got %v after %d pages", err, len(rec.calls()))
	}
	refusing, _, _ := serve(t, answer{status: 404})
	if err := refusing.Pages(context.Background(), get("/p"), nil); !rest.IsStatus(err, 404) {
		t.Fatalf("got %v", err)
	}
}

func TestTheSystemClockAndDefaultsServeAClientLeftEmpty(t *testing.T) {
	client, _, _ := serve(t, answer{status: 200, body: ` `})
	client.Clock = nil
	answer, err := client.Do(context.Background(), get("/x"))
	var out map[string]any
	if err != nil || answer.Decode(&out) != nil || out != nil {
		t.Fatalf("got %+v, %v", answer, err)
	}
	tokens := &rest.Tokens{Fetch: func(context.Context) (rest.Token, error) {
		return rest.Token{Value: fakeToken, Expires: time.Now().Add(time.Hour)}, nil
	}}
	if value, err := tokens.Value(context.Background()); err != nil || value != fakeToken {
		t.Fatalf("got %v", err)
	}
	if value, err := tokens.Value(context.Background()); err != nil || value != fakeToken {
		t.Fatalf("got %v", err)
	}
}
