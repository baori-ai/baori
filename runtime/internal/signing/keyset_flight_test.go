package signing_test

import (
	"crypto/rsa"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

// slowSet answers the first fetch at once with its first set, and holds every later one, which answers with the
// whole set, until it is released or given up.
type slowSet struct {
	first   string
	body    string
	fetches atomic.Int32
	entered chan struct{}
	release chan struct{}
}

func (s *slowSet) RoundTrip(request *http.Request) (*http.Response, error) {
	body := s.body
	if s.fetches.Add(1) == 1 {
		body = s.first
	} else {
		s.entered <- struct{}{}
		select {
		case <-s.release:
		case <-request.Context().Done():
			return nil, request.Context().Err()
		}
	}
	return &http.Response{
		StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{},
		Request: request,
	}, nil
}

func bothKeys(key *rsa.PrivateKey) string {
	one, other := setOf(key, "k1"), setOf(key, "k2")
	return strings.TrimSuffix(one, "]}") + "," + strings.TrimPrefix(other, `{"keys":[`)
}

// laterOn is a clock at a fixed instant, two minutes on once later is set.
func laterOn(later *atomic.Bool) func() time.Time {
	start := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	return func() time.Time {
		if later.Load() {
			return start.Add(2 * time.Minute)
		}
		return start
	}
}

func TestAC22ASlowFetchDoesNotHoldUpACheckForAKeptKeyAndChecksShareOneFetch(t *testing.T) {
	key := teamsKey(t)
	slow := &slowSet{first: setOf(key, "k1"), body: bothKeys(key), entered: make(chan struct{}, 1)}
	slow.release = make(chan struct{})
	var later atomic.Bool
	keys := signing.NewKeySet(slow, issuerKeys, laterOn(&later))
	if _, err := keys.Key("k1"); err != nil {
		t.Fatal(err)
	}
	later.Store(true)
	fetched, joined := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := keys.Key("k3")
		fetched <- err
	}()
	<-slow.entered
	go func() {
		_, err := keys.Key("k2")
		joined <- err
	}()
	for range 3 {
		if _, err := keys.Key("k1"); err != nil {
			t.Fatalf("a kept key while the set is fetched: %v", err)
		}
	}
	close(slow.release)
	if err := <-fetched; !errors.Is(err, signing.ErrNoKey) {
		t.Fatalf("a key id the set does not hold: got %v, want it not found after the fetch landed", err)
	}
	if err := <-joined; err != nil {
		t.Fatalf("a check that came while the set was fetched: %v", err)
	}
	if found, err := keys.Key("k2"); err != nil || found.Public == nil {
		t.Fatalf("the slow fetch did not land its keys: %v", err)
	}
	if got := slow.fetches.Load(); got != 2 {
		t.Errorf("got %d fetches, want 2", got)
	}
}
