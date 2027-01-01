package waking_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/server/waking"
)

func request(path string) *http.Request {
	return httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
}

func TestACallPassesWhenTheDatabaseNeverSleepsOrIsAwake(t *testing.T) {
	refuse := func(http.ResponseWriter, int, string, ...string) { t.Error("a call that may pass was answered") }
	awake := func(_ context.Context, within time.Duration) error {
		if within != waking.Within {
			t.Errorf("the caller is held for %s", within)
		}
		return nil
	}
	for _, one := range []waking.Awake{nil, awake} {
		if !waking.Pass(httptest.NewRecorder(), request("/runs"), one, refuse, slog.New(slog.DiscardHandler)) {
			t.Error("a call to a store that can answer did not pass")
		}
	}
}

func TestACallToAWakingDatabaseIsToldWhenToAskAgain(t *testing.T) {
	var logged bytes.Buffer
	var status int
	var said []string
	answer := func(_ http.ResponseWriter, code int, sentence string, more ...string) {
		status, said = code, append([]string{sentence}, more...)
	}
	asleep := func(context.Context, time.Duration) error { return errors.New("still paused") }
	w := httptest.NewRecorder()
	if waking.Pass(w, request("/runs"), asleep, answer, slog.New(slog.NewTextHandler(&logged, nil))) {
		t.Fatal("a call passed to a database that is asleep")
	}
	if status != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "10" {
		t.Errorf("the answer was %d, to ask again after %q", status, w.Header().Get("Retry-After"))
	}
	if strings.Join(said, "|") != waking.Sentence+"|rule|"+waking.Rule {
		t.Errorf("the caller reads %v", said)
	}
	if !strings.Contains(logged.String(), "still paused") || !strings.Contains(logged.String(), "GET /runs") {
		t.Errorf("the log holds %s", logged.String())
	}
}

func TestOnlyPathsThatUseTheRunDatabaseWaitForIt(t *testing.T) {
	for path, want := range map[string]bool{
		"/api/runs": true, "/api/agentsmore": true,
		"/api/agents": false, "/api/agents/refund": false, "/api/workers": false,
		"/api/reload": false, "/api/controls/pause": false,
	} {
		if waking.Reads(path) != want {
			t.Errorf("%s: reads the run database should be %v", path, want)
		}
	}
}

func TestTheWaitForTheDatabaseCountsAgainstTheCallersTime(t *testing.T) {
	came := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	var ctx context.Context
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { ctx = r.Context() })
	waking.Arrived(next, func() time.Time { return came }).ServeHTTP(httptest.NewRecorder(), request("/runs"))
	if left := waking.Left(ctx, came.Add(20*time.Second), 25*time.Second); left != 5*time.Second {
		t.Errorf("%s are left after 20 of 25 seconds", left)
	}
	if left := waking.Left(ctx, came.Add(time.Minute), 25*time.Second); left != time.Second {
		t.Errorf("%s are left after a minute", left)
	}
	if left := waking.Left(context.Background(), came, 25*time.Second); left != 25*time.Second {
		t.Errorf("a call with no arrival has %s", left)
	}
}
