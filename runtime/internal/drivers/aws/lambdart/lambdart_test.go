package lambdart_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
	"github.com/baori-ai/baori/runtime/internal/proxied"
)

const (
	fixed    = `{"answered":true}`
	sourceIP = "203.0.113.7"
	jsonType = "application/json"
	// fieldMethod is where payload 2.0 names the HTTP method.
	fieldMethod = "method"
	// fieldSource is where payload 2.0 names the caller's address.
	fieldSource = "sourceIp"
)

// urlEvent is a function URL request in payload format 2.0, signed with IAM.
func urlEvent(t *testing.T, change func(map[string]any)) string {
	t.Helper()
	e := map[string]any{
		"version": "2.0", "rawPath": "/api/runs/run_1/events", "rawQueryString": "from=0",
		"headers": map[string]string{"accept": "text/event-stream"},
		"requestContext": map[string]any{
			"domainName": "abc123.lambda-url.eu-west-3.on.aws",
			"http":       map[string]string{fieldMethod: "GET", fieldSource: sourceIP},
			"authorizer": map[string]any{"iam": map[string]string{"accountId": "123456789012"}},
		},
	}
	if change != nil {
		change(e)
	}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func guard(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	g := httptest.NewServer(handler)
	t.Cleanup(g.Close)
	return g
}

func loop(api *fakeAPI, g *httptest.Server) lambdart.Loop {
	return lambdart.Loop{API: api.address(), Guard: g.URL, Fallback: []byte(fixed)}
}

func once(t *testing.T, l lambdart.Loop) {
	t.Helper()
	if err := l.Once(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// @obligation AC-1
func TestAC1AFunctionAddressRequestReachesTheGuardWithItsKeyAndWithoutSigningOrHopHeaders(t *testing.T) {
	seen := make(chan *http.Request, 1)
	bodies := make(chan string, 1)
	g := guard(t, func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen <- r
		bodies <- string(body)
	})
	api := newFakeAPI(t, queued{id: "a1", event: urlEvent(t, func(e map[string]any) {
		e["rawPath"], e["rawQueryString"] = "/api/runs", "wait=20"
		e["body"], e["isBase64Encoded"] = base64.StdEncoding.EncodeToString([]byte(`{"agent":"refund"}`)), true
		e["cookies"] = []string{"a=1", "b=2"}
		e["headers"] = map[string]string{
			"authorization": "AWS4-HMAC-SHA256 Credential=fake", "x-amz-date": "20261124T120000Z",
			"x-amz-security-token": "fake-token", "x-amz-content-sha256": "fake", "connection": "keep-alive",
			"proxy-authorization": "fake", "content-type": jsonType, proxied.Header: "10.0.0.1",
			"baori-authorization": "Bearer fake-guard-key",
		}
		e["requestContext"].(map[string]any)["http"] = map[string]string{fieldMethod: "POST", fieldSource: sourceIP}
	})})
	once(t, loop(api, g))
	r, body := <-seen, <-bodies
	if r.Method != http.MethodPost || r.URL.Path != "/api/runs" || r.URL.RawQuery != "wait=20" ||
		body != `{"agent":"refund"}` || !strings.HasPrefix(r.Host, "127.0.0.1:") {
		t.Fatalf("the guard got %s %s?%s %q on %s", r.Method, r.URL.Path, r.URL.RawQuery, body, r.Host)
	}
	checkForwardedHeaders(t, r.Header)
}

// checkForwardedHeaders holds what reaches the guard: the caller's address, cookies, key and content type, and none of
// the signing, proxy or caller-written headers.
func checkForwardedHeaders(t *testing.T, header http.Header) {
	t.Helper()
	if header.Get(proxied.Header) != sourceIP || header.Get("Cookie") != "a=1; b=2" ||
		header.Get("Authorization") != "Bearer fake-guard-key" || header.Get("Content-Type") != jsonType {
		t.Fatalf("the guard got the headers %v", header)
	}
	for _, name := range []string{
		"X-Amz-Date", "X-Amz-Security-Token", "X-Amz-Content-Sha256", "Proxy-Authorization", proxied.KeyHeader,
	} {
		if header.Get(name) != "" {
			t.Fatalf("the guard got %s", name)
		}
	}
}

// @obligation AC-2
func TestAC2TheAnswerStreamsAsThePreludeTheSeparatorAndEachPieceAsItArrives(t *testing.T) {
	api := newFakeAPI(t, queued{id: "a2", event: urlEvent(t, nil)})
	g := guard(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, piece := range []string{": one\n\n", ": two\n\n", ": three\n\n"} {
			_, _ = io.WriteString(w, piece)
			w.(http.Flusher).Flush()
			arrived(t, api, piece)
		}
	})
	once(t, loop(api, g))
	a := api.answered("a2")
	if !a.streamed || a.errorType != "" || a.errorBody != "" {
		t.Fatalf("the answer was not one clean stream: %+v", a)
	}
	if _, body := split(t, a); body != ": one\n\n: two\n\n: three\n\n" {
		t.Fatalf("the streamed body is %q", body)
	}
}

// arrived waits until the fake Runtime API has received the piece, so the next piece is written only once the first
// reached Lambda: a bootstrap that buffered the answer would never get there.
func arrived(t *testing.T, api *fakeAPI, piece string) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case got := <-api.pieces:
			if strings.Contains(got, piece) {
				return
			}
		case <-timeout:
			t.Errorf("the piece %q never reached the Runtime API while the answer was open", piece)
			return
		}
	}
}

// @obligation AC-3
func TestAC3TheGuardStatusContentTypeAndCookiesTravelInThePrelude(t *testing.T) {
	api := newFakeAPI(t, queued{id: "a3", event: urlEvent(t, nil)})
	g := guard(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", jsonType)
		w.Header().Add("Set-Cookie", "session=fake; HttpOnly")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":"no such run"}`)
	})
	once(t, loop(api, g))
	a := api.answered("a3")
	p, body := split(t, a)
	if a.contentType != lambdart.IntegrationType || p.StatusCode != http.StatusNotFound ||
		p.Headers["Content-Type"] != jsonType || len(p.Cookies) != 1 || p.Cookies[0] != "session=fake; HttpOnly" {
		t.Fatalf("the answer carried %s and the prelude %+v", a.contentType, p)
	}
	if _, there := p.Headers["Set-Cookie"]; there || body != `{"error":"no such run"}` {
		t.Fatalf("the prelude kept Set-Cookie or the body is %q", body)
	}
}

// @obligation AC-4
func TestAC4AFailureMidStreamEndsWithFixedTrailersAndNoSecret(t *testing.T) {
	const secret = "planted-secret-value"
	api := newFakeAPI(t, queued{id: "a4", event: urlEvent(t, nil)})
	g := guard(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, ": one\n\n")
		w.(http.Flusher).Flush()
		conn, buffered, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = buffered.WriteString("zz " + secret + "\r\n")
		_ = buffered.Flush()
		_ = conn.Close()
	})
	once(t, loop(api, g))
	a := api.answered("a4")
	decoded, err := base64.StdEncoding.DecodeString(a.errorBody)
	if err != nil || a.errorType != "Baori.StreamBroken" ||
		string(decoded) != `{"errorType":"Baori.StreamBroken","errorMessage":"The answer stopped before it was complete."}` {
		t.Fatalf("the trailers are %q %q (%v)", a.errorType, decoded, err)
	}
	if strings.Contains(string(a.raw)+a.errorType+string(decoded), secret) {
		t.Fatal("the planted secret reached the Runtime API")
	}
	if _, body := split(t, a); body != ": one\n\n" {
		t.Fatalf("the body before the failure is %q", body)
	}
}

// @obligation AC-5
func TestAC5ACleanEndCarriesNoTrailersAndTheLoopAsksForTheNextInvocation(t *testing.T) {
	api := newFakeAPI(t,
		queued{id: "a5-1", event: urlEvent(t, nil)},
		queued{id: "a5-2", event: `{"baori":"wake"}`},
	)
	g := guard(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "done") })
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- loop(api, g).Run(ctx) }()
	<-api.kept
	<-api.kept
	cancel()
	if err := <-stopped; err == nil {
		t.Fatal("the loop stopped with no reason")
	}
	if a := api.answered("a5-1"); a.errorType != "" || a.errorBody != "" || !a.streamed {
		t.Fatalf("a clean stream carried %+v", a)
	}
	if string(api.answered("a5-2").raw) != fixed {
		t.Fatal("the loop did not answer the next invocation")
	}
}

// @obligation AC-6
func TestAC6EveryOtherInvocationGetsTheFixedAnswerBufferedAndNeverReachesTheGuard(t *testing.T) {
	events := map[string]string{
		"a wake":      `{"baori":"wake"}`,
		"a scheduler": `{"source":"aws.scheduler"}`,
		"the front door": urlEvent(t, func(e map[string]any) {
			e["requestContext"].(map[string]any)["domainName"] = "abc.execute-api.eu-west-3.amazonaws.com"
		}),
		"a forged function address with no IAM caller": urlEvent(t, func(e map[string]any) {
			delete(e["requestContext"].(map[string]any), "authorizer")
		}),
		"payload 1.0": urlEvent(t, func(e map[string]any) { e["version"] = "1.0" }),
		"not JSON":    "plain words",
	}
	for name, event := range events {
		t.Run(name, func(t *testing.T) {
			g := guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })
			api := newFakeAPI(t, queued{id: "a6", event: event})
			once(t, loop(api, g))
			if a := api.answered("a6"); a.streamed || string(a.raw) != fixed || a.contentType != jsonType {
				t.Fatalf("the invocation got %+v", a)
			}
		})
	}
}

// @obligation AC-7
func TestAC7AnUnreachableGuardIsReportedAsAnInvocationErrorWithNoStream(t *testing.T) {
	closed := guard(t, func(http.ResponseWriter, *http.Request) {})
	closed.Close()
	api := newFakeAPI(t, queued{id: "a7", event: urlEvent(t, nil)})
	once(t, loop(api, closed))
	a := api.answered("a7")
	if a.kind != kindError || a.streamed || a.errorType != "Baori.GuardUnreachable" ||
		string(a.raw) != `{"errorType":"Baori.GuardUnreachable","errorMessage":"The runtime could not reach its guard."}` {
		t.Fatalf("an unreachable guard gave %+v %s", a, a.raw)
	}
}

// @obligation AC-8
func TestAC8TheStreamEndsBeforeTheDeadlineWithTheTimeLimitTrailers(t *testing.T) {
	end := time.Now().Add(time.Hour)
	api := newFakeAPI(t, queued{id: "a8", deadline: end, event: urlEvent(t, nil)})
	g := guard(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, ": open\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	l := loop(api, g)
	l.Margin = time.Minute
	l.Now = func() time.Time { return end.Add(-time.Minute - 50*time.Millisecond) }
	once(t, l)
	a := api.answered("a8")
	if a.errorType != "Baori.TimeLimit" {
		t.Fatalf("a stream at its deadline ended with %+v", a)
	}
	if _, body := split(t, a); body != ": open\n\n" {
		t.Fatalf("the body before the time limit is %q", body)
	}
}
