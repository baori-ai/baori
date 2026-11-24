package server_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/proxied"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

// sendFrom sends one request to the guard's handler as if it came over the given connection, with the proxy's caller
// header when one is named.
func sendFrom(handler http.Handler, method, path, remote, caller string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(`{}`))
	r.Host, r.RemoteAddr = "127.0.0.1:4317", remote
	r.Header.Set("Content-Type", "application/json")
	if caller != "" {
		r.Header.Set(proxied.Header, caller)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

// @obligation AC-9
func TestAC9ALoopbackCallAProxyMarkedIsNotLocal(t *testing.T) {
	cases := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"a plain loopback call", nil, http.StatusOK},
		{"a call a proxy marked", map[string]string{proxied.Header: "203.0.113.7"}, http.StatusForbidden},
		{"a call marked with no address", map[string]string{proxied.Header: "nowhere"}, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, _, _ := routedSite(t)
			w := httptest.NewRecorder()
			s.server.Handler().ServeHTTP(w, eventRequest(t, s.keys.ops, "127.0.0.1:5000", `{"name":"x"}`, tc.headers))
			expect(t, "status", w.Code, tc.want)
		})
	}
}

// @obligation AC-9
func TestAC9EachProxiedCallerHasItsOwnTicketBucketAndTheHeaderFromAfarIsIgnored(t *testing.T) {
	s := newSite(t)
	now := time.Now()
	s.server.MountTickets(tickets.Handler(&ticketHost{}, ticketBytes(), func() time.Time { return now },
		slog.New(slog.DiscardHandler)))
	handler := s.server.Handler()
	path := tickets.Path + "nothing"
	for range door.HintPerMinute {
		sendFrom(handler, http.MethodPost, path, "127.0.0.1:50000", "203.0.113.7")
	}
	if over := sendFrom(handler, http.MethodPost, path, "127.0.0.1:50000", "203.0.113.7"); over.Code !=
		http.StatusTooManyRequests {
		t.Fatalf("the first caller was not limited: %d", over.Code)
	}
	if other := sendFrom(handler, http.MethodPost, path, "127.0.0.1:50000", "198.51.100.9"); other.Code ==
		http.StatusTooManyRequests {
		t.Fatal("a second proxied caller shared the first caller's bucket")
	}
	for range door.HintPerMinute {
		sendFrom(handler, http.MethodPost, path, "192.0.2.10:40000", "198.51.100.20")
	}
	if spoofed := sendFrom(handler, http.MethodPost, path, "192.0.2.10:40000", "198.51.100.21"); spoofed.Code !=
		http.StatusTooManyRequests {
		t.Fatalf("a remote connection escaped its bucket by naming another caller: %d", spoofed.Code)
	}
}
