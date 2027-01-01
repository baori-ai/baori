package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	outgoing "github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	tellsPeople  = "This is an AI agent, not a person."
	tellingPart  = `"manifest":{"job":"Answer.","disclosure":{"on":true,"sentence":"` + tellsPeople + `"}},`
	disclosedKey = "disclosure"
)

// newTellingSite routes the waited agent, which tells people it is an AI and answers at once.
func newTellingSite(t *testing.T) *callerSite {
	t.Helper()
	c := newCallerSite(t)
	close(c.release)
	c.files["waited.json"] = &fstest.MapFile{Data: []byte(strings.Replace(waitedPlan, "{", "{"+tellingPart, 1))}
	c.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	return c
}

func (c *callerSite) answered(body string) map[string]any {
	c.t.Helper()
	got := c.send(http.MethodPost, runsPath, "wait=90", body)
	if got.status != http.StatusOK {
		c.t.Fatalf("got %d %s, want the finished answer", got.status, got.body)
	}
	return decoded[map[string]any](c.t, got.body)
}

func threadBody(thread string) string {
	return strings.Replace(runBody, "{", `{"threadId":"`+thread+`",`, 1)
}

func TestAC132AnAPIAnswerAndItsSignedDeliveryCarryTheSentenceOnTheFirstRunOfAConversationOnly(t *testing.T) {
	c := newTellingSite(t)
	for at, want := range []struct {
		body string
		says any
	}{
		{threadBody("th_1"), tellsPeople},
		{threadBody("th_1"), nil},
		{threadBody("th_2"), tellsPeople},
		{runBody, tellsPeople},
	} {
		answer := c.answered(want.body)
		if answer[disclosedKey] != want.says {
			t.Errorf("answer %d carries %v, want %v", at, answer[disclosedKey], want.says)
		}
		runID, _ := answer["runId"].(string)
		read := decoded[struct {
			Run store.Run `json:"run"`
		}](t, c.send(http.MethodGet, runsPath+"/"+runID, "", "").body)
		body, err := outgoing.BodyOf(read.Run, time.Unix(0, 0))
		if err != nil {
			t.Fatal(err)
		}
		var sent map[string]any
		if err := json.Unmarshal(body, &sent); err != nil {
			t.Fatal(err)
		}
		if sent[disclosedKey] != want.says {
			t.Errorf("delivery %d carries %v, want %v", at, sent[disclosedKey], want.says)
		}
	}
}

func TestAC133ARepeatedRequestGivesItsOwnRunAgainAndStartsNoSecondFirstMessage(t *testing.T) {
	s, _ := deliveringSite(t, declaredHook)
	first := s.pickOnce("again-1", ticketInput(), "")
	again := s.pickOnce("again-1", ticketInput(), "")
	if field(t, first.body, "runId") != field(t, again.body, "runId") {
		t.Fatalf("the repeat gave %s, want %s", again.body, first.body)
	}
	s.engine.Wait()
	runs, err := s.store.Runs("")
	if err != nil || len(runs) != 1 || runs[0].Disclosure != tellsPeople {
		t.Fatalf("got %d runs, %v, want the one that carries the sentence", len(runs), err)
	}
}
