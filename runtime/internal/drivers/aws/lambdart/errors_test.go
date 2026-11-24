package lambdart_test

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
)

// callBuffer holds every call the refused-answer test makes before it reads them.
const callBuffer = 16

func TestAStreamPastItsSizeCapEndsWithTheSizeLimitTrailers(t *testing.T) {
	api := newFakeAPI(t, queued{id: "cap", event: urlEvent(t, nil)})
	g := guard(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", 4096))
	})
	l := loop(api, g)
	l.MaxStream = 1024
	once(t, l)
	if a := api.answered("cap"); a.errorType != "Baori.SizeLimit" {
		t.Fatalf("a stream past its cap ended with %+v", a)
	}
}

func TestABodyThatIsNotBase64IsAnInvocationError(t *testing.T) {
	g := guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })
	api := newFakeAPI(t, queued{id: "b64", event: urlEvent(t, func(e map[string]any) {
		e["body"], e["isBase64Encoded"] = "%%%", true
	})})
	once(t, loop(api, g))
	if a := api.answered("b64"); a.kind != kindError {
		t.Fatalf("a body that is not base64 gave %+v", a)
	}
}

func TestAPathThatDoesNotStartWithASlashNeverLeavesTheMachine(t *testing.T) {
	g := guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })
	api := newFakeAPI(t, queued{id: "path", event: urlEvent(t, func(e map[string]any) {
		e["rawPath"] = "@elsewhere.example/x"
	})})
	once(t, loop(api, g))
	if a := api.answered("path"); a.kind != kindError {
		t.Fatalf("a path with no leading slash gave %+v", a)
	}
}

func TestAMethodTheGuardCannotTakeIsAnInvocationError(t *testing.T) {
	g := guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })
	api := newFakeAPI(t, queued{id: "method", event: urlEvent(t, func(e map[string]any) {
		e["requestContext"].(map[string]any)["http"] = map[string]string{fieldMethod: "NO SUCH", fieldSource: sourceIP}
	})})
	once(t, loop(api, g))
	if a := api.answered("method"); a.kind != kindError {
		t.Fatalf("a method the guard cannot take gave %+v", a)
	}
}

func TestTheRuntimeAPIAddressIsReadFromTheEnvironment(t *testing.T) {
	if api, under := lambdart.Under(func(string) string { return "" }); under || api != "" {
		t.Fatal("an unset Runtime API read as Lambda")
	}
	set := func(key string) string { return map[string]string{lambdart.Key: "x:1"}[key] }
	if api, under := lambdart.Under(set); !under || api != "x:1" {
		t.Fatal("a set Runtime API was not read")
	}
}

func TestAnInvocationWithNoRequestIDIsRefused(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "{}")
	}))
	t.Cleanup(api.Close)
	l := lambdart.Loop{API: strings.TrimPrefix(api.URL, "http://")}
	if err := l.Once(t.Context()); err == nil || !strings.Contains(err.Error(), "no request id") {
		t.Fatalf("an invocation with no request id gave %v", err)
	}
}

func TestARefusedAnswerIsAnErrorAndTheLoopKeepsGoingUntilItsContextEnds(t *testing.T) {
	calls := make(chan string, callBuffer)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls <- r.URL.Path
		if r.Method == http.MethodGet {
			w.Header().Set(requestID, "refused")
			return
		}
		http.Error(w, "no", http.StatusBadRequest)
	}))
	t.Cleanup(api.Close)
	l := lambdart.Loop{API: strings.TrimPrefix(api.URL, "http://"), Fallback: []byte(fixed)}
	if err := l.Once(t.Context()); err == nil || !strings.Contains(err.Error(), "status 400") {
		t.Fatalf("a refused answer gave %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- l.Run(ctx) }()
	for range 6 {
		<-calls
	}
	cancel()
	if err := <-stopped; err == nil {
		t.Fatal("the loop stopped with no reason")
	}
}

func TestAnUnreachableRuntimeAPIIsAnError(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	l := lambdart.Loop{API: strings.TrimPrefix(closed.URL, "http://")}
	if err := l.Once(t.Context()); err == nil {
		t.Fatal("an unreachable Runtime API gave no error")
	}
}

func TestARuntimeAPIThatRefusesAStreamIsAnError(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go refuseStreams(listener, urlEvent(t, nil))
	g := guard(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "x") })
	l := lambdart.Loop{API: listener.Addr().String(), Guard: g.URL}
	if err := l.Once(t.Context()); err == nil {
		t.Fatal("a refused stream gave no error")
	}
}

// refuseStreams hands out one invocation, then answers the streamed answer with a refusal at once.
func refuseStreams(listener net.Listener, event string) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer func() { _ = conn.Close() }()
			r, err := http.ReadRequest(bufio.NewReader(conn))
			if err != nil {
				return
			}
			if r.Method == http.MethodGet {
				_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\n"+requestID+": s\r\nContent-Length: "+
					strconv.Itoa(len(event))+"\r\nConnection: close\r\n\r\n"+event)
				return
			}
			_, _ = io.WriteString(conn, "HTTP/1.1 413 Request Entity Too Large\r\nContent-Length: 0\r\n"+
				"Connection: close\r\n\r\n")
		}()
	}
}

// The fake refuses what Lambda refuses, so a test passing against it means the answer had the right shape.
func TestTheFakeRuntimeAPIRefusesAStreamedAnswerThatIsNotChunked(t *testing.T) {
	api := newFakeAPI(t, queued{id: "shape", event: "{}"})
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, api.server.URL+nextPath, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	post, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, api.server.URL+prefix+"shape/response",
		strings.NewReader("{}"+nul8+"x"))
	post.Header.Set(mode, "streaming")
	post.Header.Set("Content-Type", lambdart.IntegrationType)
	answered, err := http.DefaultClient.Do(post)
	if err != nil {
		t.Fatal(err)
	}
	_ = answered.Body.Close()
	if answered.StatusCode != http.StatusBadRequest || len(api.refused) != 1 {
		t.Fatalf("the fake took a buffered streamed answer: %d %v", answered.StatusCode, api.refused)
	}
}
