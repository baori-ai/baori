package local_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/local"
)

const (
	chatPath  = "/v1/chat/completions"
	embedPath = "/v1/embeddings"
	listPath  = "/v1/models"
	asked     = "llama3.1-8b"
	planted   = "PLANTED-TEXT"
)

// shelf is a local server that answers every call with a status and its list with the handler given, and records what
// it was asked, in order.
type shelf struct {
	status int
	list   http.HandlerFunc

	mu   sync.Mutex
	seen []*http.Request
}

func (s *shelf) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.seen = append(s.seen, r.Clone(context.Background()))
		s.mu.Unlock()
		if strings.HasSuffix(r.URL.Path, listPath) && s.list != nil {
			s.list(w, r)
			return
		}
		http.Error(w, planted+" "+r.Header.Get("Authorization"), s.status)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// paths is what the server was asked, in order.
func (s *shelf) paths() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	paths := make([]string, 0, len(s.seen))
	for _, r := range s.seen {
		paths = append(paths, r.Method+" "+r.URL.Path)
	}
	return strings.Join(paths, ", ")
}

func listing(list string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(list)) }
}

func hostOf(address string) string { return strings.TrimPrefix(address, "http://") }

// called makes one chat call to an address with a key, within the time given.
func called(t *testing.T, address string, within time.Duration) models.Answer {
	t.Helper()
	client, err := local.New(address, sentinel, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), within)
	defer cancel()
	return client.Call(ctx, request())
}

// embedded makes one embeddings call to an address, for the model asked.
func embedded(t *testing.T, address string) models.Embedded {
	t.Helper()
	embedder, err := local.NewEmbedder(address, sentinel, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	return embedder.Embed(t.Context(), models.EmbedRequest{Model: asked, Texts: []string{"a"}})
}

func TestAC73TheListIsAskedOnceAfterA404AtTheSameAddressWithItsPrefix(t *testing.T) {
	s := &shelf{status: http.StatusNotFound, list: listing(`{"data":[{"id":"qwen3"}]}`)}
	address := s.start(t) + "/prefix/"
	answer := called(t, address, time.Minute)
	if got, want := s.paths(), "POST /prefix"+chatPath+", GET /prefix"+listPath; got != want {
		t.Fatalf("AC-73 the server was asked %s, want %s", got, want)
	}
	if answer.Outcome != models.OutcomeRefused || answer.TokensIn != 0 || answer.TokensOut != 0 || answer.Estimate {
		t.Fatalf("AC-73 the list changed more than the sentence: %+v", answer)
	}
	keyOnlyInAuthorization(t, s.seen[1])
	embedded(t, address)
	if got := s.paths(); !strings.HasSuffix(got, ", POST /prefix"+embedPath+", GET /prefix"+listPath) {
		t.Fatalf("AC-73 an embeddings call asked %s", got)
	}
}

func keyOnlyInAuthorization(t *testing.T, list *http.Request) {
	t.Helper()
	if list.Header.Get("Authorization") != "Bearer "+sentinel {
		t.Fatalf("AC-73 the list was asked with %q", list.Header.Get("Authorization"))
	}
	list.Header.Del("Authorization")
	for name, values := range list.Header {
		if strings.Contains(strings.Join(values, " "), sentinel) {
			t.Errorf("AC-73 the key is in the header %s", name)
		}
	}
	if strings.Contains(list.RequestURI, sentinel) {
		t.Errorf("AC-73 the key is in the address %s", list.RequestURI)
	}
}

func TestAC73TheListIsNeverAskedAfterAnotherAnswer(t *testing.T) {
	for _, status := range []int{
		http.StatusBadRequest, http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusInternalServerError,
	} {
		s := &shelf{status: status, list: listing(`{"data":[]}`)}
		address := s.start(t)
		called(t, address, time.Minute)
		embedded(t, address)
		if got, want := s.paths(), "POST "+chatPath+", POST "+embedPath; got != want {
			t.Errorf("AC-73 after %d the server was asked %s, want %s", status, got, want)
		}
	}
	s := &server{reply: withUsage}
	if answer := called(t, s.start(t), time.Minute); answer.Outcome != models.OutcomeAnswered || len(s.headers) != 1 {
		t.Errorf("AC-73 an answered call made %d requests and gave %+v", len(s.headers), answer)
	}
}

// stuck answers a call with a 404 at once and its list never, until the time of the call is over.
type stuck struct{}

func (stuck) Do(r *http.Request) (*http.Response, error) {
	if r.URL.Path == listPath {
		<-r.Context().Done()
		return nil, r.Context().Err()
	}
	return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
}

func TestAC73ASlowListIsLeftWhenTheTimeOfTheCallIsOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const address, within = "http://127.0.0.1:11434", 300 * time.Millisecond
		client, err := local.New(address, sentinel, stuck{})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), within)
		defer cancel()
		from := time.Now()
		answer := client.Call(ctx, request())
		if took := time.Since(from); took != within {
			t.Errorf("AC-73 the call took %s, want %s", took, within)
		}
		if answer.Outcome != models.OutcomeRefused || answer.Reason != unsure(address) {
			t.Fatalf("AC-71 AC-73 a slow list gave %+v", answer)
		}
	})
}
