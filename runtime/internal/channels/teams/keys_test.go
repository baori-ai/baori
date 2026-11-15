package teams

import (
	"crypto/rand"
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
)

// published answers each fetch of the key set from memory and counts the fetches, the way Microsoft's address would.
type published struct {
	fetches int
	status  int
	body    string
	err     error
}

func (p *published) RoundTrip(request *http.Request) (*http.Response, error) {
	p.fetches++
	if p.err != nil {
		return nil, p.err
	}
	return &http.Response{
		StatusCode: p.status, Body: io.NopCloser(strings.NewReader(p.body)), Header: http.Header{}, Request: request,
	}, nil
}

func keySetOf(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, fakeKeySize)
	if err != nil {
		t.Fatal(err)
	}
	n := base64.RawURLEncoding.EncodeToString(key.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())
	return fmt.Sprintf(`{"keys":[{"kty":"RSA","kid":"k1","n":"%s","e":"%s","endorsements":["msteams"]}]}`, n, e)
}

func TestAC37ThePublishedKeysAreFetchedOnceAndKeptADay(t *testing.T) {
	set := keySetOf(t)
	synctest.Test(t, func(t *testing.T) {
		source := &published{status: http.StatusOK, body: set}
		keys := NewKeySet(source, "", time.Now)
		for range 3 {
			if key, err := keys.Key("k1"); err != nil || key.Endorsements[0] != "msteams" {
				t.Fatalf("got %+v %v", key, err)
			}
		}
		if _, err := keys.Key("forged"); !errors.Is(err, ErrNoKey) || source.fetches != 1 {
			t.Fatalf("got %v after %d fetches, want an unknown id refused within the minute", err, source.fetches)
		}
		time.Sleep(time.Minute)
		if _, err := keys.Key("forged"); !errors.Is(err, ErrNoKey) || source.fetches != 2 {
			t.Fatalf("got %v after %d fetches, want one fetch again after a minute", err, source.fetches)
		}
		time.Sleep(24 * time.Hour)
		if _, err := keys.Key("k1"); err != nil || source.fetches != 3 {
			t.Errorf("got %v after %d fetches, want the set fetched again after a day", err, source.fetches)
		}
	})
}

func TestAKeySetThatCannotBeReadRefusesEveryKey(t *testing.T) {
	cases := map[string]*published{
		"refused":   {status: http.StatusForbidden},
		"broken":    {status: http.StatusOK, body: "not json"},
		unreachable: {err: errors.New("no route")},
	}
	for name, source := range cases {
		keys := NewKeySet(source, "https://login.botframework.com/keys", time.Now)
		if _, err := keys.Key("k1"); err == nil {
			t.Errorf("%s: got a key, want none", name)
		}
		if _, err := keys.Key("k1"); !errors.Is(err, ErrNoKey) || source.fetches != 1 {
			t.Errorf("%s: got %v after %d fetches, want no fetch again within the minute", name, err, source.fetches)
		}
	}
	if _, err := NewKeySet(&published{}, "%zz", time.Now).Key("k1"); err == nil {
		t.Error("got a key from an address that cannot be read")
	}
}
