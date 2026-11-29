package cloudsql_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/postgres/cloudsql"
)

const issued = "fake-sign-in"

// metadata is a fake of the metadata server's token address (documented at
// https://cloud.google.com/compute/docs/metadata/querying-metadata and
// https://cloud.google.com/sql/docs/postgres/iam-logins, read 28 November 2026): it answers the Metadata-Flavor
// request with the token JSON and counts the requests.
type metadata struct {
	asked  atomic.Int32
	answer func(w http.ResponseWriter)
}

func (m *metadata) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.asked.Add(1)
	if r.Header.Get("Metadata-Flavor") != "Google" ||
		r.URL.Path != "/computeMetadata/v1/instance/service-accounts/default/token" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	m.answer(w)
}

func tokenAnswer(w http.ResponseWriter) {
	w.Header().Set("Metadata-Flavor", "Google")
	_, _ = io.WriteString(w, `{"access_token":"`+issued+`","expires_in":3600,"token_type":"Bearer"}`)
}

func serve(t *testing.T, answer func(w http.ResponseWriter)) (*metadata, func(string) string) {
	t.Helper()
	m := &metadata{answer: answer}
	server := httptest.NewServer(m)
	t.Cleanup(server.Close)
	host := strings.TrimPrefix(server.URL, "http://")
	return m, func(key string) string {
		if key == cloudsql.MetadataHostSetting {
			return host
		}
		return ""
	}
}

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

// @obligation AC-50
func TestAC50TheSignInPasswordIsTheMetadataTokenKeptUntilAMinuteBeforeItExpires(t *testing.T) {
	m, env := serve(t, tokenAnswer)
	c := &clock{at: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	tokens, err := cloudsql.NewTokens(env, c.now)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := tokens.Password(t.Context()); err != nil || got != issued {
			t.Fatalf("the password is %q, %v", got, err)
		}
	}
	c.at = c.at.Add(59 * time.Minute)
	if _, err := tokens.Password(t.Context()); err != nil || m.asked.Load() != 2 {
		t.Fatalf("the metadata server was asked %d times, want once and again before the token expired (%v)",
			m.asked.Load(), err)
	}
}

// @obligation AC-50
func TestAC50AMetadataAnswerWithNoTokenIsRefusedAndNoSentenceCarriesAToken(t *testing.T) {
	answers := map[string]func(w http.ResponseWriter){
		"refused": func(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) },
		"not the metadata server": func(w http.ResponseWriter) {
			_, _ = io.WriteString(w, `{"access_token":"`+issued+`","expires_in":3600}`)
		},
		"no token": func(w http.ResponseWriter) {
			w.Header().Set("Metadata-Flavor", "Google")
			_, _ = io.WriteString(w, `{"access_token":"","expires_in":3600}`)
		},
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			_, env := serve(t, answer)
			tokens, _ := cloudsql.NewTokens(env, nil)
			_, err := tokens.Password(t.Context())
			if !errors.Is(err, cloudsql.ErrToken) || strings.Contains(err.Error(), issued) {
				t.Fatalf("the answer gave %v", err)
			}
		})
	}
}

func TestAMetadataServerThatDoesNotAnswerIsAnErrorNamingTheAccount(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	host := strings.TrimPrefix(closed.URL, "http://")
	closed.Close()
	tokens, _ := cloudsql.NewTokens(func(string) string { return host }, nil)
	if _, err := tokens.Password(t.Context()); !errors.Is(err, cloudsql.ErrToken) ||
		!strings.Contains(err.Error(), "service's account") {
		t.Fatalf("a metadata server that is down gave %v", err)
	}
}

func TestAMetadataHostOutsideThisMachineIsRefused(t *testing.T) {
	for _, host := range []string{"metadata.example.test", "10.0.0.1:80"} {
		_, err := cloudsql.NewTokens(func(string) string { return host }, nil)
		if !errors.Is(err, cloudsql.ErrMetadataHost) {
			t.Errorf("the host %s gave %v", host, err)
		}
	}
	for _, host := range []string{"localhost", "127.0.0.1:8080", "[::1]:80"} {
		if _, err := cloudsql.NewTokens(func(string) string { return host }, nil); err != nil {
			t.Errorf("the loopback host %s gave %v", host, err)
		}
	}
	if _, err := cloudsql.NewTokens(func(string) string { return "" }, nil); err != nil {
		t.Errorf("the metadata server itself gave %v", err)
	}
}

func TestTheAddressIsTheCloudSQLSocketAsTheIAMUserWithNoPassword(t *testing.T) {
	got := cloudsql.Address("acme:europe-west1:baori-db", "baori@acme.iam")
	if got != "postgres://baori%40acme.iam@/postgres?host=%2Fcloudsql%2Facme%3Aeurope-west1%3Abaori-db" {
		t.Fatalf("the address is %s", got)
	}
}
