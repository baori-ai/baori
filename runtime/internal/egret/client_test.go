package egret

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// @obligation AC-8
// AC-8: a non-HTTPS address is refused: the connector is outbound over HTTPS alone.
func TestAc8RefusesANonHTTPSAddress(t *testing.T) {
	key := newKey(t)
	clock := fixedClock{now: time.Unix(1000, 0)}
	nonce := func() string { return "n" }
	if _, err := NewClient("http://egret.example", key, clock, http.DefaultClient, nonce); err == nil {
		t.Fatalf("a non-HTTPS address was accepted")
	}
	if _, err := NewClient("https://egret.example", key, clock, http.DefaultClient, nonce); err != nil {
		t.Fatalf("an HTTPS address was refused: %v", err)
	}
}

// @obligation AC-2
// AC-2: every outbound call carries the signature, the idempotency key, the contract version and the User-Agent.
func TestAc2PostCarriesHeadersAndSignature(t *testing.T) {
	key := newKey(t)
	var seen http.Header
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		_, _ = io.ReadAll(r.Body)
		w.Header().Set("Retry-After", "7")
		_, _ = w.Write([]byte(`{"interval_seconds":30,"contract_version":"1"}`))
	}))
	defer server.Close()
	client, err := NewClient(server.URL, key, fixedClock{now: time.Unix(1000, 0)}, server.Client(), nonceSource())
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	call := Call{IdempotencyKey: "idem-1", ContractVersion: ContractVersion, Body: []byte(`{"environment":"p"}`)}
	reply, err := client.Post(context.Background(), call, "/connector/sync")
	if err != nil {
		t.Fatalf("posting: %v", err)
	}
	if seen.Get(headerIdempotency) != "idem-1" || seen.Get(headerContract) != ContractVersion {
		t.Fatalf("the call did not carry the idempotency key or contract version: %v", seen)
	}
	if seen.Get(headerUserAgent) != userAgent || seen.Get(headerSignature) == "" {
		t.Fatalf("the call did not carry the User-Agent or signature: %v", seen)
	}
	if reply.RetryAfter != 7 || reply.IntervalSeconds != 30 {
		t.Fatalf("the reply was not read: %+v", reply)
	}
}

// @obligation AC-6
// AC-6: Post refuses a call that is not valid before it reaches the network.
func TestAc6PostRefusesAnInvalidCall(t *testing.T) {
	key := newKey(t)
	clock := fixedClock{now: time.Unix(1, 0)}
	client, _ := NewClient("https://egret.example", key, clock, http.DefaultClient, nonceSource())
	if _, err := client.Post(context.Background(), Call{}, "/p"); err == nil {
		t.Fatalf("an invalid call reached the network")
	}
}

func TestPostRefusesABadReplyBody(t *testing.T) {
	key := newKey(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{not json`))
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, key, fixedClock{now: time.Unix(1, 0)}, server.Client(), nonceSource())
	call := Call{IdempotencyKey: "k", ContractVersion: ContractVersion, Body: []byte("{}")}
	if _, err := client.Post(context.Background(), call, "/p"); err == nil {
		t.Fatalf("a bad reply body was read as a reply")
	}
}

func TestReplyStatus(t *testing.T) {
	key := newKey(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, key, fixedClock{now: time.Unix(1, 0)}, server.Client(), nonceSource())
	call := Call{IdempotencyKey: "k", ContractVersion: ContractVersion, Body: []byte("{}")}
	reply, err := client.Post(context.Background(), call, "/p")
	if err != nil || reply.Status() != http.StatusTeapot {
		t.Fatalf("the reply status was not read: %d %v", reply.Status(), err)
	}
}

func TestRetryAfterReadsOnlyAPositiveInteger(t *testing.T) {
	for header, want := range map[string]int{"": 0, "-3": 0, "soon": 0, "12": 12} {
		if got := retryAfter(header); got != want {
			t.Fatalf("retryAfter(%q) = %d, want %d", header, got, want)
		}
	}
}

func nonceSource() func() string {
	n := 0
	return func() string {
		n++
		return "n" + strconv.Itoa(n)
	}
}

// @obligation AC-12
// TestReplyContractVersionMismatchRefused proves a sync reply on another contract version, or naming none, is refused
// with the contract-version code and gives back no documents to apply, a reply whose documents are not strings is
// refused, and a reply on this version carries both signed documents through.
func TestReplyContractVersionMismatchRefused(t *testing.T) {
	bodies := []string{
		`{"interval_seconds":30,"desired":"a.b.c","snapshot":"d.e.f","contract_version":"2"}`,
		`{"interval_seconds":30,"desired":"a.b.c"}`,
		`{"desired":{"environment":"p"},"contract_version":"1"}`,
		`{"interval_seconds":30,"desired":"a.b.c","snapshot":"d.e.f","contract_version":"1"}`,
	}
	n := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(bodies[n]))
		n++
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, newKey(t), fixedClock{now: time.Unix(1, 0)}, server.Client(), nonceSource())
	call := Call{IdempotencyKey: "k", ContractVersion: ContractVersion, Body: []byte("{}")}
	for i := 0; i < 2; i++ {
		reply, err := client.Post(context.Background(), call, "/connector/sync")
		if !errors.Is(err, ErrContractVersion) || err.Error() != "contract-version" || reply.Desired != "" {
			t.Fatalf("reply %d on another contract version was not refused: %+v %v", i, reply, err)
		}
	}
	if _, err := client.Post(context.Background(), call, "/connector/sync"); !errors.Is(err, ErrRefused) {
		t.Fatalf("a reply whose document is not a string was read: %v", err)
	}
	reply, err := client.Post(context.Background(), call, "/connector/sync")
	if err != nil || reply.Desired != tokenABC || reply.Snapshot != "d.e.f" {
		t.Fatalf("a reply on this version did not carry its documents: %+v %v", reply, err)
	}
}
