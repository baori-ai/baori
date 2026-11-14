package vendortest_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const host = "api.vendor.test"

func client(s *vendortest.Server) *http.Client {
	return &http.Client{
		Transport:     s.Transport(),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type answer struct {
	StatusCode    int
	ContentLength int64
	Header        http.Header
}

func ask(t *testing.T, s *vendortest.Server, key string) (answer, string, error) {
	t.Helper()
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://"+host+"/v1/things?a=1",
		strings.NewReader(`{"x":1}`))
	request.Header.Set("Authorization", "Bearer sentinel")
	if key != "" {
		request.Header.Set(vendortest.IdempotencyHeader, key)
	}
	response, err := client(s).Do(request)
	if err != nil {
		return answer{}, "", err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	return answer{response.StatusCode, response.ContentLength, response.Header}, string(body), err
}

func TestAC50AnUnscriptedRequestExecutesAndIsRecordedWithItsHeaders(t *testing.T) {
	s := vendortest.New(host)
	defer s.Close()
	response, body, err := ask(t, s, "")
	if err != nil || response.StatusCode != http.StatusOK || body != "{}" {
		t.Fatalf("an unscripted request must answer 200 {}, got %v %q %v", response, body, err)
	}
	recorded(t, s)
}

func recorded(t *testing.T, s *vendortest.Server) {
	t.Helper()
	seen := s.Seen()
	if len(seen) != 1 || seen[0].Host != host || seen[0].Path != "/v1/things" || seen[0].Query != "a=1" ||
		seen[0].Header.Get("Authorization") != "Bearer sentinel" || string(seen[0].Body) != `{"x":1}` {
		t.Errorf("the request must be recorded, got %+v", seen)
	}
	if s.Executed() != 1 || len(s.Dialed()) != 1 || s.Roots() == nil {
		t.Errorf("one execution and one dial must be counted, got %d and %v", s.Executed(), s.Dialed())
	}
}

func TestAC50ASlowAnswerArrivesAfterItsDelayOnFakeTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := vendortest.New(host)
		defer s.Close()
		s.Script(vendortest.Answer{Delay: 45 * time.Second, Body: `{"ok":true}`})
		start := time.Now()
		_, body, err := ask(t, s, "")
		if err != nil || body != `{"ok":true}` || time.Since(start) != 45*time.Second {
			t.Errorf("the answer must come at 45s, got %q %v after %s", body, err, time.Since(start))
		}
	})
}

func TestAC50ADroppedConnectionBeforeAndAfterExecuteAnswersNothing(t *testing.T) {
	for _, executes := range []bool{false, true} {
		s := vendortest.New(host)
		s.Script(vendortest.Answer{Drop: true, Execute: executes})
		if _, _, err := ask(t, s, ""); err == nil {
			t.Errorf("a dropped connection must give an error")
		}
		if want := map[bool]int{false: 0, true: 1}[executes]; s.Executed() != want {
			t.Errorf("executes %v must count %d, got %d", executes, want, s.Executed())
		}
		s.Close()
	}
}

func TestAC50ARedirectAnswers302WithItsLocation(t *testing.T) {
	s := vendortest.New(host)
	defer s.Close()
	s.Script(vendortest.Answer{Location: "https://other.vendor.test/x", Header: map[string]string{"X-A": "b"}})
	response, _, err := ask(t, s, "")
	if err != nil || response.StatusCode != http.StatusFound || response.Header.Get("Location") == "" ||
		response.Header.Get("X-A") != "b" {
		t.Errorf("a redirect must answer 302 with its location, got %v %v", response, err)
	}
}

func TestAC50AnOversizedAndAChunkedBodyAreSentWholeAndAReflectedHeaderIsEchoed(t *testing.T) {
	s := vendortest.New(host)
	defer s.Close()
	s.Script(vendortest.Answer{Size: 3000}, vendortest.Answer{Size: 3000, Chunked: true},
		vendortest.Answer{Status: http.StatusInternalServerError, Body: "echo:", Reflect: true})
	sized, body, _ := ask(t, s, "")
	if len(body) != 3000 || sized.ContentLength != 3000 {
		t.Errorf("the sized body must carry its length, got %d and %d", len(body), sized.ContentLength)
	}
	chunked, body, _ := ask(t, s, "")
	if len(body) != 3000 || chunked.ContentLength != -1 {
		t.Errorf("the chunked body must carry no length, got %d and %d", len(body), chunked.ContentLength)
	}
	failed, body, _ := ask(t, s, "")
	if failed.StatusCode != http.StatusInternalServerError || body != "echo:Bearer sentinel" {
		t.Errorf("the header must be reflected, got %d %q", failed.StatusCode, body)
	}
}

func TestAC50AReplayedIdempotencyKeyExecutesOnceAndAnswersTheFirstResult(t *testing.T) {
	s := vendortest.New(host)
	defer s.Close()
	s.Script(vendortest.Answer{Status: http.StatusServiceUnavailable},
		vendortest.Answer{Execute: true, Body: `{"id":"re_1"}`, Drop: true},
		vendortest.Answer{Execute: true, Body: `{"id":"re_2"}`})
	first, _, _ := ask(t, s, "op-1")
	_, _, dropped := ask(t, s, "op-1")
	_, body, err := ask(t, s, "op-1")
	if first.StatusCode != http.StatusServiceUnavailable || dropped == nil || err != nil || body != `{"id":"re_1"}` {
		t.Errorf("the third ask must replay the first result, got %d %v %q %v", first.StatusCode, dropped, body, err)
	}
	if s.Executed() != 1 || len(s.Seen()) != 3 {
		t.Errorf("one execution of three requests, got %d of %d", s.Executed(), len(s.Seen()))
	}
}

func TestAC50ABusyAnswerIsSentForAKeyAlreadyCarriedOut(t *testing.T) {
	s := vendortest.New(host)
	defer s.Close()
	s.Script(vendortest.Answer{Execute: true, Body: "{}"},
		vendortest.Answer{Status: http.StatusConflict, Body: `{"error":"in progress"}`, Busy: true})
	_, _, _ = ask(t, s, "op-1")
	busy, body, err := ask(t, s, "op-1")
	if err != nil || busy.StatusCode != http.StatusConflict || body != `{"error":"in progress"}` || s.Executed() != 1 {
		t.Errorf("the second ask must answer 409 and execute nothing, got %d %q %v %d", busy.StatusCode, body, err,
			s.Executed())
	}
}

func TestAC50ASlowAnswerStopsWhenTheCallerGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := vendortest.New(host)
		defer s.Close()
		s.Script(vendortest.Answer{Delay: time.Minute, Execute: true})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		request, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+"/", http.NoBody)
		if _, err := client(s).Do(request); !errors.Is(err, context.DeadlineExceeded) { //nolint:bodyclose // no answer comes
			t.Errorf("the caller's deadline must end the call, got %v", err)
		}
		synctest.Wait()
		if s.Executed() != 0 {
			t.Errorf("a request given up before its answer must not execute, got %d", s.Executed())
		}
	})
}

func TestAC50TheRebindingResolverAnswersPublicThenLoopbackAndAClosedFixtureRefusesDials(t *testing.T) {
	resolver := vendortest.NewResolver().Answer(host, "203.0.113.10", "127.0.0.1")
	first, _ := resolver.LookupNetIP(context.Background(), "ip", host)
	second, _ := resolver.LookupNetIP(context.Background(), "ip", host)
	third, _ := resolver.LookupNetIP(context.Background(), "ip", host)
	if first[0].String() != "203.0.113.10" || !second[0].IsLoopback() || !third[0].IsLoopback() {
		t.Errorf("the resolver must rebind, got %v %v %v", first, second, third)
	}
	if resolver.Lookups(host) != 3 {
		t.Errorf("three lookups must be counted, got %d", resolver.Lookups(host))
	}
	if _, err := resolver.LookupNetIP(context.Background(), "ip", "ghost.test"); err == nil {
		t.Error("an unknown host must not resolve")
	}
	s := vendortest.New(host)
	s.Close()
	if _, err := s.Dial(context.Background(), "tcp", "203.0.113.10:443"); !errors.Is(err, vendortest.ErrClosed) {
		t.Errorf("a closed fixture must refuse a dial, got %v", err)
	}
}
