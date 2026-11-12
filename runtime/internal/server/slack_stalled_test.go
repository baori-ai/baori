package server_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const promptly = 2 * time.Second

type stalledSlack struct {
	*slack.Fake
	posting chan struct{}
}

func (d stalledSlack) Post(ctx context.Context, _ string, _ channels.Card) (string, error) {
	select {
	case d.posting <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return "", ctx.Err()
}

func TestAC20AStalledPostNeverHoldsAConsoleAnswerAndShutdownStopsIt(t *testing.T) {
	posting := make(chan struct{}, 1)
	s := newSlackSite(t, shape{driver: func(fake *slack.Fake) channels.Driver {
		return stalledSlack{Fake: fake, posting: posting}
	}})
	runID := s.startRefund()
	s.engine.Wait()
	<-posting
	asked := time.Now()
	s.expectStatus(http.MethodPost, "/api/approvals/"+s.pendingID(),
		`{"decision":"approved","by":"sara","revision":1}`, http.StatusOK)
	s.engine.Wait()
	if took := time.Since(asked); took > promptly {
		t.Fatalf("the console answer took %v while a post was stalled, want it at once", took)
	}
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
	closing := time.Now()
	s.engine.Close()
	if took := time.Since(closing); took > promptly {
		t.Errorf("shutdown took %v, want the stalled post stopped", took)
	}
	for _, sent := range s.named(runID, "notify.sent") {
		if sent["card"] != nil {
			t.Errorf("got %v, want no card recorded after the post was stopped", sent)
		}
	}
}
