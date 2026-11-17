package signing_test

import (
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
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

func TestAC22CachedKeysAreNotFetchedAgainAndAnUnknownKidRefetchesOnceAMinute(t *testing.T) {
	key := teamsKey(t)
	synctest.Test(t, func(t *testing.T) {
		source := &issuerSet{body: setOf(key, "k1")}
		keys := signing.NewKeySet(source, issuerKeys, time.Now)
		for range 5 {
			if _, err := keys.Key("k1"); err != nil {
				t.Fatal(err)
			}
		}
		if source.fetches != 1 {
			t.Fatalf("got %d fetches for cached keys, want 1", source.fetches)
		}
		for range 3 {
			if _, err := keys.Key("rotated"); !errors.Is(err, signing.ErrNoKey) {
				t.Fatalf("an unknown kid: got %v", err)
			}
		}
		if source.fetches != 1 {
			t.Fatalf("got %d fetches, want no refetch within the minute of the last", source.fetches)
		}
		time.Sleep(time.Minute - time.Second)
		if _, err := keys.Key("rotated"); err == nil || source.fetches != 1 {
			t.Fatalf("one second before the minute: %d fetches", source.fetches)
		}
		time.Sleep(time.Second)
		source.body = setOf(key, "rotated")
		if _, err := keys.Key("rotated"); err != nil || source.fetches != 2 {
			t.Fatalf("at the minute: got %v after %d fetches, want the rotated key after one refetch", err,
				source.fetches)
		}
		for _, asked := range source.asked {
			if asked != issuerKeys {
				t.Errorf("fetched %s, want only the configured address", asked)
			}
		}
	})
}
