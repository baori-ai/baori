package server_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestAC61NoSigningSecretReachesAnAnswerALogOrARunEventOnTheEventPaths(t *testing.T) {
	var claims *failingClaims
	e := newEventSite(t, func(options *server.Options) {
		claims = &failingClaims{Store: options.Store, key: "2"}
		claims.failing.Store(true)
		options.Door.Repeats = door.NewRepeats(claims)
	})
	e.env["HELPDESK_WEBHOOK_SECRET"] = crmValue
	answers := []answer{
		e.deliver(contactEvents("contact.creation", 1, 2, 3)),
		e.deliver(contactEvents("contact.creation", 1, 2, 3)),
		e.deliver(strings.Replace(contactEvents("contact.creation", 4), `,"objectId":504`, "", 1)),
		e.deliver(contactEvents("deal.creation", 5)),
		e.deliver(contactEvents("contact.creation", manyEvents()...)),
		e.deliver("not json"),
		e.post(crmPath, contactEvents("contact.creation", 6), map[string]string{"X-HubSpot-Signature-v3": crmValue}),
	}
	claims.failing.Store(false)
	answers = append(answers, e.deliver(contactEvents("contact.creation", 1, 2, 3)))
	delete(e.env, "CRM_CLIENT_SECRET")
	answers = append(answers, e.deliver(contactEvents("contact.creation", 8)))
	seen := e.log.String()
	for _, got := range answers {
		header, _ := json.Marshal(got.header)
		seen += got.body + string(header)
	}
	runs, err := e.store.Runs("")
	if err != nil || len(runs) == 0 {
		t.Fatalf("no run to read: %v", err)
	}
	for _, run := range runs {
		written, _ := json.Marshal(e.events(run.ID))
		seen += string(written)
	}
	if strings.Contains(seen, crmValue) {
		t.Error("the signing secret reached an answer, a log line or a run event")
	}
	if !strings.Contains(seen, "CRM_CLIENT_SECRET") || !strings.Contains(seen, `type="not subscribed"`) {
		t.Error("the scan read no refusal or no skipped event, so it proves nothing")
	}
}

func manyEvents() []int {
	ids := make([]int, 101)
	for i := range ids {
		ids[i] = 100 + i
	}
	return ids
}

// unkept keeps no repeat record, as a store that fails after the run started.
type unkept struct {
	store.Store
}

func (unkept) SettleRepeat(store.Repeat, time.Time) (bool, error) {
	return false, errors.New("the store did not answer")
}

func TestARunWhoseRepeatRecordIsNotKeptIsAnsweredAndLoggedByItsIDOnly(t *testing.T) {
	e := newEventSite(t, func(options *server.Options) {
		options.Door.Repeats = door.NewRepeats(unkept{options.Store})
	})
	got := e.deliver(contactEvents("contact.creation", 1))
	if got.status != http.StatusAccepted || len(runIDs(t, got.body)) != 3 {
		t.Fatalf("got %d %s, want the runs answered", got.status, got.body)
	}
	if !strings.Contains(e.log.String(), "its repeat record was not kept") {
		t.Errorf("the log does not name the unkept record: %s", e.log.String())
	}
	big := e.post(crmPath, "["+strings.Repeat(" ", 1<<20)+"]", nil)
	if big.status != http.StatusBadRequest || e.runCount() != 3 {
		t.Errorf("a body over 1 MiB got %d with %d runs", big.status, e.runCount())
	}
}

// @obligation AC-3
// TestAC3AnUnsubscribedEventLogsNeitherItsTypeNorItsID proves the CodeQL clear-text logging finding on logUnstarted
// stays closed: an event of a type no route declares, with recognisable type and id values, is logged as not
// subscribed, and neither value reaches the started-no-run line.
func TestAC3AnUnsubscribedEventLogsNeitherItsTypeNorItsID(t *testing.T) {
	e := newEventSite(t)
	body := strings.Replace(contactEvents("type-value-7d1e", 1), `"eventId":1`, `"eventId":"id-value-4b2f"`, 1)
	if got := e.deliver(body); got.status != http.StatusAccepted || e.runCount() != 1 {
		t.Fatalf("got %d %s with %d runs, want the plain route's run alone", got.status, got.body, e.runCount())
	}
	lines := strings.Split(e.log.String(), "\n")
	unstarted := 0
	for _, line := range lines {
		if !strings.Contains(line, "a webhook event started no run") {
			continue
		}
		unstarted++
		if strings.Contains(line, "type-value-7d1e") || strings.Contains(line, "id-value-4b2f") ||
			!strings.Contains(line, `type="not subscribed"`) {
			t.Errorf("the line names a request value or no fixed type: %s", line)
		}
	}
	if unstarted == 0 {
		t.Fatalf("no started-no-run line to read: %s", e.log.String())
	}
}
