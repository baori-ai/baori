package ecr_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/ecr"
)

const (
	fakePassword = "synthetic-registry-password-4417"
	proxy        = "https://123456789012.dkr.ecr.eu-west-1.amazonaws.com"
)

type seen struct {
	target, auth string
}

func client(t *testing.T, answer string, status int) (ecr.Client, *seen) {
	t.Helper()
	got := &seen{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.target, got.auth = r.Header.Get("X-Amz-Target"), r.Header.Get("Authorization")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)
	return ecr.Client{Call: &call.Client{
		Settings: aws.Settings{Region: "eu-west-1", Endpoint: server.URL}, Host: ecr.Host, Service: ecr.Service,
		Credentials: func(key string) string { return "synthetic-" + strings.ToLower(key) }, Retry: call.Retry{Attempts: 1},
	}}, got
}

func answerWith(user, password string) string {
	token := base64.StdEncoding.EncodeToString([]byte(user + ":" + password))
	return `{"authorizationData":[{"authorizationToken":"` + token + `","expiresAt":1.7e9,` +
		`"proxyEndpoint":"` + proxy + `"}]}`
}

// TestAC5TheTokenIsFetchedFromTheSeamSignedForTheRegistryAPI proves the call goes to the endpoint seam's host as a
// signed GetAuthorizationToken and that the token reads back as the registry user, address and expiry.
func TestAC5TheTokenIsFetchedFromTheSeamSignedForTheRegistryAPI(t *testing.T) {
	c, got := client(t, answerWith("AWS", fakePassword), http.StatusOK)
	token, err := c.Token(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.target != "AmazonEC2ContainerRegistry_V20150921.GetAuthorizationToken" ||
		!strings.Contains(got.auth, "/eu-west-1/ecr/aws4_request") {
		t.Fatalf("AC-5 the call was %+v", got)
	}
	if token.Endpoint != proxy || token.Expires.Year() != 2023 {
		t.Fatalf("AC-5 the token is for %q expiring %v", token.Endpoint, token.Expires)
	}
	header := authOf(t, token)
	if header["username"] != "AWS" || header["password"] != fakePassword || header["serveraddress"] != proxy {
		t.Fatal("AC-5 the registry auth header does not carry the credential")
	}
}

func authOf(t *testing.T, token ecr.Token) map[string]string {
	t.Helper()
	raw, err := base64.URLEncoding.DecodeString(token.Auth())
	var header map[string]string
	if err != nil || json.Unmarshal(raw, &header) != nil {
		t.Fatalf("AC-5 the registry auth header is not base64 JSON: %v", err)
	}
	return header
}

// TestAC5TheTokenNeverPrintsAndNoErrorHoldsIt proves every way to format a token is redacted, and a refusal or a bad
// answer names the fix without the credential.
func TestAC5TheTokenNeverPrintsAndNoErrorHoldsIt(t *testing.T) {
	c, _ := client(t, answerWith("AWS", fakePassword), http.StatusOK)
	token, _ := c.Token(context.Background())
	encoded, _ := json.Marshal(token)
	for _, shown := range []string{
		fmt.Sprint(token), fmt.Sprintf("%v %+v %#v %s", token, token, token, token), string(encoded),
		fmt.Sprint(&token), fmt.Sprintf("%+v", struct{ T ecr.Token }{token}),
	} {
		if strings.Contains(shown, fakePassword) || strings.Contains(shown, "AWS:") {
			t.Fatalf("AC-5 a token printed its credential: %q", shown)
		}
	}
	for name, tc := range map[string]struct {
		answer string
		status int
	}{
		"denied":      {`{"__type":"AccessDeniedException","message":"` + fakePassword + `"}`, http.StatusForbidden},
		"no data":     {`{"authorizationData":[]}`, http.StatusOK},
		"not base64":  {`{"authorizationData":[{"authorizationToken":"!!","proxyEndpoint":"` + proxy + `"}]}`, http.StatusOK},
		"no password": {answerWith("AWS", ""), http.StatusOK},
	} {
		bad, _ := client(t, tc.answer, tc.status)
		_, err := bad.Token(context.Background())
		if err == nil || strings.Contains(err.Error(), fakePassword) {
			t.Fatalf("AC-5 %s gave %v", name, err)
		}
		if tc.status == http.StatusOK && !errors.Is(err, ecr.ErrToken) {
			t.Fatalf("AC-5 %s is not an ErrToken: %v", name, err)
		}
	}
}
