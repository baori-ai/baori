package proxied_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/proxied"
)

func request(remote, named string) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	r.RemoteAddr = remote
	if named != "" {
		r.Header.Set(proxied.Header, named)
	}
	return r
}

func TestALoopbackProxyNamesTheCallerAddress(t *testing.T) {
	address, ok := proxied.Caller(request("127.0.0.1:50000", "203.0.113.7"))
	if !ok || address.String() != "203.0.113.7" {
		t.Fatalf("the caller reads %v %v", address, ok)
	}
}

func TestTheHeaderFromAConnectionThatIsNotLoopbackIsIgnored(t *testing.T) {
	if address, ok := proxied.Caller(request("198.51.100.4:50000", "203.0.113.7")); ok {
		t.Fatalf("a remote connection named the caller %v", address)
	}
}

func TestAHeaderThatIsNotAnAddressNamesNoCallerButStillMarksTheCall(t *testing.T) {
	r := request("[::1]:50000", "not-an-address")
	if _, ok := proxied.Caller(r); ok {
		t.Fatal("a header that is not an address named a caller")
	}
	if !proxied.Marked(r) {
		t.Fatal("a call carrying the header was not marked")
	}
}

func TestALoopbackCallWithoutTheHeaderNamesNoCallerAndIsNotMarked(t *testing.T) {
	r := request("127.0.0.1:50000", "")
	if _, ok := proxied.Caller(r); ok || proxied.Marked(r) {
		t.Fatal("a plain loopback call was read as proxied")
	}
}

func TestAnEmptyHeaderNamesNoCallerButStillMarksTheCall(t *testing.T) {
	r := request("127.0.0.1:50000", "")
	r.Header.Set(proxied.Header, "")
	if _, ok := proxied.Caller(r); ok || !proxied.Marked(r) {
		t.Fatal("an empty header named a caller or left the call local")
	}
}

func TestAnUnreadableConnectionAddressNamesNoCaller(t *testing.T) {
	if _, ok := proxied.Caller(request("pipe", "203.0.113.7")); ok {
		t.Fatal("an unreadable connection address named a caller")
	}
}

func TestTheHostAProxyNamesCountsOnlyFromTheLoopbackBesideTheCallersAddress(t *testing.T) {
	const loopback, own, caller, reached = "127.0.0.1:4000", "own.example", "198.51.100.7", "guard.shop.example"
	for _, c := range []struct{ from, address, host, want string }{
		{loopback, caller, reached, reached},
		{loopback, "", reached, own},
		{loopback, caller, "", own},
		{"203.0.113.9:4000", caller, reached, own},
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+own+"/", http.NoBody)
		r.RemoteAddr = c.from
		if c.address != "" {
			r.Header.Set(proxied.Header, c.address)
		}
		if c.host != "" {
			r.Header.Set(proxied.HostHeader, c.host)
		}
		if got := proxied.Host(r); got != c.want {
			t.Errorf("from %s with %q and %q the host is %q, want %q", c.from, c.address, c.host, got, c.want)
		}
	}
}
