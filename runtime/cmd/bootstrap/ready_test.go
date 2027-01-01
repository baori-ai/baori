package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
)

// Two programs no machine has, for a copy whose processes cannot start.
const (
	noGuard = "/no/such/guard"
	noNode  = "/no/such/node"
)

// pings is the Runtime API with one warm-up ping after the other, and what each was answered.
type pings struct {
	mu   sync.Mutex
	said []string
	got  chan string
}

func (p *pings) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/next") {
		w.Header().Set("Lambda-Runtime-Aws-Request-Id", "ping")
		_, _ = io.WriteString(w, lambdart.PingEvent)
		return
	}
	body, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	p.said = append(p.said, r.URL.Path[strings.LastIndex(r.URL.Path, "/"):]+" "+string(body))
	first := len(p.said) == 1
	p.mu.Unlock()
	if first {
		p.got <- p.said[0]
	}
	w.WriteHeader(http.StatusAccepted)
}

// lambdaOn runs the image under a Runtime API of pings and gives the first answer and the exit code.
func lambdaOn(t *testing.T, img image, guardAddr string) (<-chan string, <-chan int) {
	t.Helper()
	api := &pings{got: make(chan string, 1)}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	values := map[string]string{lambdart.Key: strings.TrimPrefix(server.URL, "http://"), keyGuardAddr: guardAddr}
	code := make(chan int, 1)
	go func() { code <- run(t.Context(), env(values), img, &lockedLog{}) }()
	return api.got, code
}

// The guard's port takes a connection long before its schedules are armed, and it answers a request only after. The
// ping waits for that answer, so a guard that still starts is never called started.
//
// @obligation AC-11
func TestAC11ThePingIsAnsweredOnlyOnceTheGuardServes(t *testing.T) {
	t.Setenv(helperKey, "term")
	img, _ := standIns(t)
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	said, _ := lambdaOn(t, img, listener.Addr().String())
	select {
	case early := <-said:
		t.Fatalf("AC-11 the ping of a guard that still starts was answered %s", early)
	case <-time.After(300 * time.Millisecond):
	}
	guard := &http.Server{Handler: http.NotFoundHandler(), ReadHeaderTimeout: time.Second}
	t.Cleanup(func() { _ = guard.Close() })
	go func() { _ = guard.Serve(listener) }()
	if got := <-said; got != `/response {"guard":"started","worker":"started","node":"v25.0.0","answered":true}` {
		t.Fatalf("AC-11 the ping of a serving guard was answered %s", got)
	}
}

// A guard that ended, as one that could not arm a schedule does, is an error to the ping, so AWS sends it again, and
// the copy ends after that answer, so the next call starts a new one.
//
// @obligation AC-11
func TestAC11APingToAGuardThatEndedIsAnErrorAndEndsTheCopy(t *testing.T) {
	for name, set := range map[string]func(*testing.T, *image){
		"it stopped":       func(t *testing.T, _ *image) { t.Helper(); t.Setenv(helperKey, "fail") },
		"it never started": func(_ *testing.T, img *image) { img.guard, img.node = noGuard, noNode },
	} {
		t.Run(name, func(t *testing.T) {
			img, addr := standIns(t)
			set(t, &img)
			said, code := lambdaOn(t, img, addr)
			if got := <-said; !strings.HasPrefix(got, "/error ") || !strings.Contains(got, "Baori.GuardNotReady") {
				t.Fatalf("AC-11 the ping was answered %s", got)
			}
			if got := <-code; got != 1 {
				t.Fatalf("AC-11 the bootstrap gave %d", got)
			}
		})
	}
}
