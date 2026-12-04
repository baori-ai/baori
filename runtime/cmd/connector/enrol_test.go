package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/enrolcode"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

const (
	envProduction  = "production"
	keyEnrolCode   = "BAORI_ENROL_CODE"
	keyEnvironment = "BAORI_ENVIRONMENT"
)

// egretEnrol stands in for Egret's enrol endpoint over the enrolment code registry, answering a refusal with its code.
func egretEnrol(t *testing.T, registry *enrolcode.Registry, now func() time.Time) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request egret.EnrolRequest
		_ = json.NewDecoder(r.Body).Decode(&request)
		if err := registry.Redeem(request.Environment, request.Code, request.PublicKey, now()); err != nil {
			w.WriteHeader(http.StatusGone)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": err.Error()})
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(server.Close)
	return server
}

// @obligation AC-15
// TestEnrolCodeSingleUseExpiryRateLimitHash proves an enrolment code used twice, used after its expiry of minutes, or
// tried past the per-environment attempt limit is refused with an audit record each, the code is stored only as its
// hash, and enrolment completes only after both fingerprints match.
func TestEnrolCodeSingleUseExpiryRateLimitHash(t *testing.T) {
	registry := enrolcode.New()
	now := time.Unix(10_000, 0)
	code := registry.Issue(envProduction, now)
	for _, stored := range registry.Stored() {
		if strings.Contains(stored, code) || len(stored) != 64 {
			t.Fatalf("the code is kept in the clear: %s", stored)
		}
	}
	expectRedeem(t, registry, envProduction, code, now, nil)
	expectRedeem(t, registry, envProduction, code, now, egret.ErrCodeUsed)
	if p, _ := registry.Enrolment(envProduction); p.Confirmed {
		t.Fatalf("enrolment completed before the fingerprints were confirmed")
	}
	expectConfirmedOnlyOnMatch(t, registry, now)
	expired := registry.Issue("staging", now)
	expectRedeem(t, registry, "staging", expired, now.Add(enrolcode.DefaultTTL), egret.ErrCodeExpired)
	limited := registry.Issue("limited", now)
	for i := 0; i < enrolcode.DefaultAttempts; i++ {
		_ = registry.Redeem("limited", "guess", "pk", now)
	}
	expectRedeem(t, registry, "limited", limited, now, egret.ErrCodeRateLimited)
	later := now.Add(enrolcode.DefaultWindow)
	expectRedeem(t, registry, "limited", registry.Issue("limited", later), later, nil)
	expectAudited(t, registry, code)
}

func expectConfirmedOnlyOnMatch(t *testing.T, registry *enrolcode.Registry, now time.Time) {
	t.Helper()
	mismatch := registry.Confirm(envProduction, "s", "d", "s", "other", now)
	if !errors.Is(mismatch, egret.ErrFingerprintMismatch) {
		t.Fatalf("a fingerprint mismatch completed the enrolment: %v", mismatch)
	}
	if err := registry.Confirm(envProduction, "s", "d", "s", "d", now); err != nil {
		t.Fatalf("matching fingerprints did not complete: %v", err)
	}
	if p, ok := registry.Enrolment(envProduction); !ok || !p.Confirmed || p.PublicKey != "pk" {
		t.Fatalf("the enrolment did not complete: %+v", p)
	}
}

func expectRedeem(t *testing.T, registry *enrolcode.Registry, environment, code string, at time.Time, want error) {
	t.Helper()
	err := registry.Redeem(environment, code, "pk", at)
	if want == nil && err != nil || want != nil && !errors.Is(err, want) {
		t.Fatalf("redeeming in %s gave %v, want %v", environment, err, want)
	}
}

func expectAudited(t *testing.T, registry *enrolcode.Registry, code string) {
	t.Helper()
	refused := map[string]int{}
	for _, record := range registry.Audit() {
		refused[record.Code]++
		if strings.Contains(record.Code, code) {
			t.Fatalf("the audit carries the code")
		}
	}
	for _, want := range []string{
		"enrol-code-used", "enrol-code-expired", "enrol-rate-limited", "fingerprint-mismatch", "enrol-code-unknown",
	} {
		if refused[want] == 0 {
			t.Fatalf("no audit record for %s: %v", want, refused)
		}
	}
}

// @obligation AC-16
// TestEnrolStopsWithNamedReason proves an operator starting the connector with an expired or already used code, or with
// fingerprints that differ, sees enrolment stop and print the named reason enrol-code-expired, enrol-code-used or
// fingerprint-mismatch.
func TestEnrolStopsWithNamedReason(t *testing.T) {
	registry := enrolcode.New()
	clock := time.Unix(20_000, 0)
	server := egretEnrol(t, registry, func() time.Time { return clock })
	code := registry.Issue(envProduction, clock)
	_ = registry.Redeem(envProduction, code, "pk", clock)
	expired := registry.Issue("staging", clock.Add(-time.Hour))
	cases := map[string]map[string]string{
		"enrol-code-used":    {keyEnrolCode: code, keyEnvironment: envProduction},
		"enrol-code-expired": {keyEnrolCode: expired, keyEnvironment: "staging"},
		"fingerprint-mismatch": {
			keyEnrolCode: "x", keyEnvironment: envProduction,
			"BAORI_EXPECT_SERVER_FINGERPRINT": "wrong", "BAORI_EXPECT_DOCUMENT_FINGERPRINT": "wrong",
		},
	}
	for reason, extra := range cases {
		values := connectorEnv(t, server, extra)
		var stderr bytes.Buffer
		if code := runMain(nil, envFrom(values), &stderr, egret.Serve); code != 1 {
			t.Fatalf("%s did not stop the connector: %d", reason, code)
		}
		if !strings.Contains(stderr.String(), "connector: stopped: "+reason) {
			t.Fatalf("the connector did not print %s: %s", reason, stderr.String())
		}
		if strings.Contains(stderr.String(), extra[keyEnrolCode]) {
			t.Fatalf("the connector printed the code")
		}
	}
	if !errors.Is(reasonOf("other"), egret.Refusal{Code: "enrol-refused"}) {
		t.Fatalf("an unnamed reason was not a plain refusal")
	}
	if !errors.Is(enroller("http://egret", "p")(context.Background(), nil, egret.EnrolRequest{}), egret.ErrRefused) {
		t.Fatalf("an enrol over plain HTTP was sent")
	}
}

// TestEnrollerSendsTheRequest proves a good code enrols over HTTPS with the environment set, and a call that cannot be
// built or sent is an error.
func TestEnrollerSendsTheRequest(t *testing.T) {
	registry := enrolcode.New()
	now := time.Unix(30_000, 0)
	server := egretEnrol(t, registry, func() time.Time { return now })
	code := registry.Issue(envProduction, now)
	send := enroller(server.URL, envProduction)
	if err := send(context.Background(), server.Client(), egret.EnrolRequest{Code: code, PublicKey: "pk"}); err != nil {
		t.Fatalf("a good code did not enrol: %v", err)
	}
	if p, ok := registry.Enrolment(envProduction); !ok || p.PublicKey != "pk" {
		t.Fatalf("the enrol request did not reach Egret: %+v", p)
	}
	if enroller("https://127.0.0.1:1", "p")(context.Background(), nil, egret.EnrolRequest{}) == nil {
		t.Fatalf("an unreachable Egret enrolled")
	}
	if enroller("https://bad host", "p")(context.Background(), nil, egret.EnrolRequest{}) == nil {
		t.Fatalf("a bad address enrolled")
	}
}

// heldWriter signals the first line it is given and holds it until released, so a test can catch a sweep mid-write.
type heldWriter struct {
	once    sync.Once
	entered chan struct{}
	release chan struct{}
}

func (h *heldWriter) Write(p []byte) (int, error) {
	h.once.Do(func() { close(h.entered) })
	<-h.release
	return len(p), nil
}

// TestStoppedSweepWritesNothingAfter proves the caller's wait for the retention sweep does not return while the sweep
// is still writing: the connector stops its sweep before it returns, so nothing reaches the output after it stopped.
func TestStoppedSweepWritesNothingAfter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		parts, err := (wiring{ctx: t.Context(), clock: chainClock{}}).chainOf(envFrom(nil), dir)
		if err != nil {
			t.Fatalf("building the chain: %v", err)
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Fatalf("removing the state folder: %v", err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		out := &heldWriter{entered: make(chan struct{}), release: make(chan struct{})}
		sweeps := &sync.WaitGroup{}
		(wiring{clock: scheduler.SystemClock{}, log: out, ctx: ctx, sweeps: sweeps}).sweep(parts)
		<-out.entered
		cancel()
		stopped := make(chan struct{})
		go func() {
			sweeps.Wait()
			close(stopped)
		}()
		synctest.Wait()
		select {
		case <-stopped:
			t.Fatalf("the wait for the sweep returned while the sweep was still writing")
		default:
		}
		close(out.release)
		<-stopped
	})
}
