package delivery_test

import (
	"context"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// @obligation AC-14
func TestAC14ARebindingNameAnHTTPURLOrARedirectIsRefusedAndNothingReachesThatAddress(t *testing.T) {
	refused := []string{
		"10.0.0.7", "192.168.1.4", "::1", "::ffff:127.0.0.1", "100.64.3.2", "169.254.169.254", "fd00::5",
		"fd00:ec2::254", "fe80::1", "0.0.0.0", "::", "::ffff:10.0.0.1",
		"64:ff9b::a9fe:a9fe", "64:ff9b::7f00:1", "2002:a00:1::1", "::a00:1", "198.18.0.1", "2001::1",
	}
	for _, address := range refused {
		seen := &dials{}
		fence := connections.Fence{Resolver: resolver{address: netip.MustParseAddr(address)}, Dial: seen.dial}
		sender := delivery.Sender{Fence: fence, Now: time.Now}
		got := sender.Send(context.Background(), attemptTo("https://hooks.rebind.example/in"))
		if got.Delivered || got.Retry || got.Class != delivery.ClassRefused || seen.count() != 0 {
			t.Errorf("%s: got %+v after %d dials, want refused with no dial", address, got, seen.count())
		}
	}
	refusesPlainHTTP(t)
	refusesRedirects(t)
}

// refusesPlainHTTP checks an http url and one with credentials are refused before any dial.
func refusesPlainHTTP(t *testing.T) {
	t.Helper()
	seen := &dials{}
	plain := delivery.Sender{Fence: connections.Fence{Dial: seen.dial}, Now: time.Now}
	for _, target := range []string{"http://hooks.example/in", "https://user:pass@hooks.example/in"} {
		if got := plain.Send(context.Background(), attemptTo(target)); got.Class != delivery.ClassURL || got.Retry {
			t.Errorf("%s: got %+v, want refused as not an https url", target, got)
		}
	}
	if seen.count() != 0 {
		t.Errorf("a refused url dialled %v", seen.seen)
	}
}

// refusesRedirects checks a 301 or 302 stops the attempt and the address it names gets nothing.
func refusesRedirects(t *testing.T) {
	t.Helper()
	for _, code := range []int{http.StatusMovedPermanently, http.StatusFound} {
		onward := newReceiver(t, status(http.StatusOK))
		first := newReceiver(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, onward.url("/stolen"), code)
		})
		sender := delivery.Sender{Fence: first.fence(&dials{}), Now: time.Now}
		got := sender.Send(context.Background(), attemptTo(first.url("/in")))
		if got.Delivered || got.Retry || got.Status != code || onward.hits() != 0 {
			t.Errorf("%d: got %+v and the onward address got %d requests, want stopped and none", code, got, onward.hits())
		}
	}
}

// @obligation AC-15
func TestAC15TheProxyInTheEnvironmentIsNotUsedAndOnlyTheCheckedAddressIsDialled(t *testing.T) {
	proxy := newReceiver(t, status(http.StatusOK))
	t.Setenv("HTTPS_PROXY", proxy.server.URL)
	t.Setenv("HTTP_PROXY", proxy.server.URL)
	t.Setenv("NO_PROXY", "")
	target := newReceiver(t, status(http.StatusNoContent))
	seen := &dials{}
	sender := delivery.Sender{Fence: target.fence(seen), Now: time.Now}
	if got := sender.Send(context.Background(), attemptTo(target.url("/in"))); !got.Delivered {
		t.Fatalf("got %+v, want delivered", got)
	}
	if proxy.hits() != 0 || target.hits() != 1 {
		t.Errorf("the proxy got %d and the receiver %d requests, want 0 and 1", proxy.hits(), target.hits())
	}
	want := target.server.Listener.Addr().String()
	if seen.count() != 1 || seen.seen[0] != want {
		t.Errorf("dialled %v, want only the checked address %s", seen.seen, want)
	}
}

// @obligation AC-16
func TestAC16TwoSendsCarryOneDeliveryIDAndEachAFreshSignatureVerifiedInsideTheWindowOnly(t *testing.T) {
	target := newReceiver(t, status(http.StatusOK))
	clock := newClock()
	sender := delivery.Sender{Fence: target.fence(&dials{}), Now: clock.Now}
	for range 2 {
		if got := sender.Send(context.Background(), attemptTo(target.url("/in"))); !got.Delivered {
			t.Fatalf("got %+v, want delivered", got)
		}
		clock.move(30 * time.Second)
	}
	first, second := target.got[0].Header, target.got[1].Header
	if first.Get(signing.DeliveryIDHeader) != testDeliveryID || second.Get(signing.DeliveryIDHeader) != testDeliveryID {
		t.Errorf("the delivery ids are %q and %q, want both dlv_test",
			first.Get(signing.DeliveryIDHeader), second.Get(signing.DeliveryIDHeader))
	}
	if first.Get(signing.DeliveryTimestampHeader) == second.Get(signing.DeliveryTimestampHeader) ||
		first.Get(signing.DeliverySignatureHeader) == second.Get(signing.DeliverySignatureHeader) {
		t.Error("the second send reused the first timestamp or signature")
	}
	for i, header := range []http.Header{first, second} {
		sent := clock.now.Add(time.Duration(i-2) * 30 * time.Second)
		check := func(after time.Duration) error {
			return signing.Verify(signing.Request{
				Scheme: signing.SchemeHMAC, Secret: testSecret, Header: header, Body: target.bodies[i],
				Now: sent.Add(after), Headers: signing.DeliveryHeaders(),
			})
		}
		if err := check(299 * time.Second); err != nil {
			t.Errorf("send %d at 299 s: %v, want verified", i+1, err)
		}
		if err := check(301 * time.Second); err == nil {
			t.Errorf("send %d at 301 s verified, want refused", i+1)
		}
	}
}

// @obligation AC-18
func TestAC18TwoXXDeliversRetryableAnswersRetryAndRedirectsAndOtherFourXXStop(t *testing.T) {
	cases := []struct {
		code               int
		delivered, retried bool
	}{
		{200, true, false},
		{204, true, false},
		{408, false, true},
		{429, false, true},
		{500, false, true},
		{503, false, true},
		{301, false, false},
		{302, false, false},
		{404, false, false},
		{400, false, false},
	}
	for _, c := range cases {
		target := newReceiver(t, status(c.code))
		got := delivery.Sender{Fence: target.fence(&dials{}), Now: time.Now}.Send(context.Background(),
			attemptTo(target.url("/in")))
		if got.Delivered != c.delivered || got.Retry != c.retried {
			t.Errorf("%d: got %+v, want delivered %v retried %v", c.code, got, c.delivered, c.retried)
		}
	}
	release := make(chan struct{})
	hanging := newReceiver(t, func(http.ResponseWriter, *http.Request) { <-release })
	defer close(release)
	bounded, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	got := delivery.Sender{Fence: hanging.fence(&dials{}), Now: time.Now}.Send(bounded, attemptTo(hanging.url("/in")))
	if got.Class != delivery.ClassTimeout || !got.Retry {
		t.Errorf("a hanging receiver gave %+v, want a timeout that retries", got)
	}
	if delivery.AttemptTimeout != 10*time.Second {
		t.Errorf("an attempt is bounded at %s, want 10s", delivery.AttemptTimeout)
	}
}

// signatureSent is the Baori-Signature a receiver got on its request n, from 0.
func signatureSent(r *receiver, n int) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.got[n].Header.Get(signing.DeliverySignatureHeader)
}

// @obligation SV-30
// @obligation AC-17
func TestAC17AnAttemptWithAPreviousSecretCarriesBothSignaturesInOneHeader(t *testing.T) {
	target := newReceiver(t, status(http.StatusOK))
	clock := newClock()
	attempt := attemptTo(target.url("/in"))
	attempt.Previous = previousValue
	sender := delivery.Sender{Fence: target.fence(&dials{}), Now: clock.Now}
	if got := sender.Send(context.Background(), attempt); !got.Delivered {
		t.Fatalf("got %+v, want delivered", got)
	}
	stamp := signing.Stamp(clock.Now())
	want := signing.Sign(testSecret, stamp, attempt.Body) + "," + signing.Sign(previousValue, stamp, attempt.Body)
	if len(target.got[0].Header.Values(signing.DeliverySignatureHeader)) != 1 || signatureSent(target, 0) != want {
		t.Errorf("sent %v, want one header %q", target.got[0].Header.Values(signing.DeliverySignatureHeader), want)
	}
}

// @obligation SV-30
// @obligation AC-17
func TestAC17AnAttemptWithNoPreviousSecretCarriesTheSingleSignatureByteForByte(t *testing.T) {
	target := newReceiver(t, status(http.StatusOK))
	clock := newClock()
	attempt := attemptTo(target.url("/in"))
	sender := delivery.Sender{Fence: target.fence(&dials{}), Now: clock.Now}
	if got := sender.Send(context.Background(), attempt); !got.Delivered {
		t.Fatalf("got %+v, want delivered", got)
	}
	if want := signing.Sign(testSecret, signing.Stamp(clock.Now()), attempt.Body); signatureSent(target, 0) != want {
		t.Errorf("sent %q, want exactly %q", signatureSent(target, 0), want)
	}
}
