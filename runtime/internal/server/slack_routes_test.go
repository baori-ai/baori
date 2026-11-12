package server_test

import (
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
)

func TestAC15AnAnswersRouteNeedsAChannelAndAPressNeedsFakes(t *testing.T) {
	plain := newSite(t)
	plain.expectStatus(http.MethodPost, "/webhooks/slack/answers", `{}`, http.StatusNotFound)
	plain.expectStatus(http.MethodPost, "/api/channels/slack/press", `{"approvalId":"a"}`, http.StatusNotFound)
	s := newSlackSite(t, shape{})
	_, approval := s.waiting()
	body := slack.Body(button(channels.PressApprove, saraSlack, approval))
	header := slack.Sign(signingSentinel, s.clock.Now(), body)
	if status, _ := s.postTo("/webhooks/teams/answers", header, body); status != http.StatusNotFound {
		t.Errorf("got %d, want 404 for a connection with no channel", status)
	}
	big := make([]byte, 2<<20)
	if status, _ := s.postTo("/webhooks/slack/answers", header, big); status != http.StatusBadRequest {
		t.Errorf("got %d, want 400 for a body over the cap", status)
	}
	s.expectStatus(http.MethodPost, "/api/channels/slack/press", `{"approvalId":"`+approval.ID+`"}`, http.StatusNotFound)
}
