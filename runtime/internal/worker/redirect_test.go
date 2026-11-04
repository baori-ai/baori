package worker_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/worker"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

func redirectStatuses() []int {
	return []int{
		http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect,
	}
}

// redirecting serves a worker that sends every request to another address, and counts what reaches that address.
func redirecting(t *testing.T, status int) (*worker.Client, *atomic.Int64) {
	t.Helper()
	reached := &atomic.Int64{}
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	t.Cleanup(elsewhere.Close)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", elsewhere.URL)
		w.WriteHeader(status)
	}))
	t.Cleanup(front.Close)
	return worker.New(front.URL), reached
}

// @obligation AC-45
func TestARedirectIsNeverFollowedOnAnyEndpoint(t *testing.T) {
	for _, status := range redirectStatuses() {
		client, reached := redirecting(t, status)
		for endpoint, send := range endpoints(client) {
			if err := send(); !errors.Is(err, wire.ErrNoAnswer) {
				t.Errorf("%d on %s: got %v, want no usable answer", status, endpoint, err)
			}
		}
		if err := client.Health(context.Background()); err == nil {
			t.Errorf("%d on /health: got no error", status)
		}
		if got := reached.Load(); got != 0 {
			t.Errorf("%d: %d requests reached the other address, want none", status, got)
		}
	}
}

// @obligation AC-45
func TestA3xxIsNoUsableAnswerWhateverItsBodySays(t *testing.T) {
	bodies := map[string][]string{
		conditionEndpoint: {`{"result":false}`, `{"result":true}`, `{"error":{"message":"x"}}`},
		executeEndpoint:   {`{"output":{}}`, `{"error":{"message":"x"}}`},
		mapEndpoint:       {`{"input":{"amount":1}}`},
		outputEndpoint:    {`{"output":1}`},
		fakeEndpoint:      {`{"output":1}`},
		reconcileEndpoint: {`{"outcome":"done"}`},
	}
	for endpoint, list := range bodies {
		for _, body := range list {
			for _, status := range []int{http.StatusMultipleChoices, http.StatusFound, http.StatusNotModified, 399} {
				t.Run(endpoint+" "+body, func(t *testing.T) {
					if err := callEndpoint(t, endpoint, status, body); !errors.Is(err, wire.ErrNoAnswer) {
						t.Errorf("status %d: got %v, want no usable answer", status, err)
					}
				})
			}
		}
	}
}
