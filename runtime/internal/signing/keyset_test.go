package signing_test

import (
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const issuerKeys = "https://id.example/keys"

// issuerSet answers each fetch of an issuer's key set from memory and counts the fetches and where they went.
type issuerSet struct {
	fetches int
	asked   []string
	body    string
}

func (p *issuerSet) RoundTrip(request *http.Request) (*http.Response, error) {
	p.fetches++
	p.asked = append(p.asked, request.URL.String())
	return &http.Response{
		StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(p.body)), Header: http.Header{},
		Request: request,
	}, nil
}

func setOf(key *rsa.PrivateKey, kid string) string {
	n := base64.RawURLEncoding.EncodeToString(key.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())
	return fmt.Sprintf(`{"keys":[{"kty":"RSA","kid":"%s","n":"%s","e":"%s"}]}`, kid, n, e)
}

// fetchedAfter asks for a kid and fails unless the answer and the count of fetches are the ones wanted.
func fetchedAfter(t *testing.T, keys *signing.KeySet, source *issuerSet, kid string, want int) error {
	t.Helper()
	_, err := keys.Key(kid)
	if source.fetches != want {
		t.Fatalf("asking for %s: got %d fetches, want %d", kid, source.fetches, want)
	}
	return err
}

func cachedAndRefused(t *testing.T, keys *signing.KeySet, source *issuerSet) {
	t.Helper()
	for range 5 {
		if err := fetchedAfter(t, keys, source, "k1", 1); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		if err := fetchedAfter(t, keys, source, "rotated", 1); !errors.Is(err, signing.ErrNoKey) {
			t.Fatalf("an unknown kid within the minute: got %v", err)
		}
	}
}

func TestAC22CachedKeysAreNotFetchedAgainAndAnUnknownKidRefetchesOnceAMinute(t *testing.T) {
	key := teamsKey(t)
	synctest.Test(t, func(t *testing.T) {
		source := &issuerSet{body: setOf(key, "k1")}
		keys := signing.NewKeySet(source, issuerKeys, time.Now)
		cachedAndRefused(t, keys, source)
		time.Sleep(time.Minute - time.Second)
		if err := fetchedAfter(t, keys, source, "rotated", 1); err == nil {
			t.Fatal("one second before the minute, an unknown kid was found")
		}
		time.Sleep(time.Second)
		source.body = setOf(key, "rotated")
		if err := fetchedAfter(t, keys, source, "rotated", 2); err != nil {
			t.Fatalf("at the minute: got %v, want the rotated key after one refetch", err)
		}
		if slices.ContainsFunc(source.asked, func(asked string) bool { return asked != issuerKeys }) {
			t.Errorf("fetched %v, want only the configured address", source.asked)
		}
	})
}
