package connector_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

const noteBody = "Thanks for writing to us, Robin."

func noteInput(body string) map[string]any {
	return map[string]any{
		hsProperties:   map[string]any{"hs_note_body": body, "hs_timestamp": "2026-11-15T09:00:00Z"},
		"associations": []any{map[string]any{"to": map[string]any{"id": "501"}}},
	}
}

func TestAC10ALimitLeftOutIs10200IsAcceptedAnd201IsRefusedBeforeTheCall(t *testing.T) {
	h := newHubSpot(t)
	h.api.Script(vendortest.Answer{Body: `{"total":0,"results":[]}`}, vendortest.Answer{Body: `{"total":0,"results":[]}`})
	for _, limit := range []any{nil, float64(200)} {
		more := map[string]any{}
		if limit != nil {
			more["limit"] = limit
		}
		if _, err := h.call("search-deals", searchFor("ovens", more)); err != nil {
			t.Fatalf("limit %v: %v", limit, err)
		}
	}
	for _, bad := range []map[string]any{
		searchFor("ovens", map[string]any{"limit": float64(201)}),
		searchFor("dealname:x", nil),
		{"filterGroups": []any{map[string]any{"filters": []any{map[string]any{
			"value": "ovens", "propertyName": hsAmount, "operator": "GT",
		}}}}},
	} {
		if _, err := h.call("search-deals", bad); err == nil {
			t.Errorf("%v was sent", bad)
		}
	}
	if len(h.api.Seen()) != 2 {
		t.Fatalf("%d requests were sent, want the two accepted ones", len(h.api.Seen()))
	}
}

func TestAC11ANonNumericContactDealOrNoteIDIsRefusedBeforeAnyRequest(t *testing.T) {
	h := newHubSpot(t)
	for grant, input := range map[string]map[string]any{
		"get-contact":  {hsContact: "../deals/1"},
		"get-deal":     {hsDeal: "abc"},
		"update-deal":  {hsDeal: "1 OR 2", hsProperties: map[string]any{hsAmount: "5"}},
		"search-notes": searchFor("501 OR 1", nil),
		"create-note": {
			hsProperties:   map[string]any{"hs_note_body": "x", "hs_timestamp": "2026-11-15T09:00:00Z"},
			"associations": []any{map[string]any{"to": map[string]any{"id": "robin"}}},
		},
	} {
		if _, err := h.call(grant, input); err == nil {
			t.Errorf("%s took %v", grant, input)
		}
	}
	if len(h.api.Seen()) != 0 {
		t.Fatalf("%d requests were sent", len(h.api.Seen()))
	}
}

func TestAC12A429RateLimitFailsWithTheWaitItNamesAndIsNotRetried(t *testing.T) {
	h := newHubSpot(t)
	limited := `{"status":"error","errorType":"RATE_LIMIT","policyName":"TEN_SECONDLY_ROLLING"}`
	h.api.Script(vendortest.Answer{
		Status: http.StatusTooManyRequests, Body: limited,
		Header: map[string]string{"X-HubSpot-RateLimit-Interval-Milliseconds": "10000"},
	})
	_, err := h.call("get-contact", map[string]any{hsContact: "501"})
	if err == nil || !strings.Contains(err.Error(), "rate limited. Try again in 10s") || len(h.api.Seen()) != 1 {
		t.Fatalf("a 429 gave %v after %d requests", err, len(h.api.Seen()))
	}
	h.api.Script(vendortest.Answer{Status: http.StatusTooManyRequests, Body: limited})
	_, err = h.call("search-contacts", searchFor("robin.example@example.com", nil))
	if err == nil || !strings.Contains(err.Error(), "Try again in 1s") || len(h.api.Seen()) != 2 || len(h.waits) != 0 {
		t.Fatalf("a search 429 gave %v after %d requests and waits %v", err, len(h.api.Seen()), h.waits)
	}
}

func TestAC16ANoteWriteWhoseAnswerIsLostIsUnknownAndNotSentAgain(t *testing.T) {
	h := newHubSpot(t)
	h.api.Script(vendortest.Answer{Execute: true, Drop: true})
	_, err := h.call("create-note", noteInput(noteBody))
	if err == nil || len(h.api.Seen()) != 1 || h.api.Executed() != 1 {
		t.Fatalf("a lost note gave %v after %d requests", err, len(h.api.Seen()))
	}
}

func TestAC17ANoteHubSpotRefusesEndsWithItsReasonAndIsNotRetried(t *testing.T) {
	h := newHubSpot(t)
	refused := `{"status":"error","category":"OBJECT_NOT_FOUND","message":"vendor-words"}`
	h.api.Script(vendortest.Answer{Status: http.StatusNotFound, Body: refused})
	_, err := h.call("create-note", noteInput(noteBody))
	if err == nil || !strings.Contains(err.Error(), "404") || len(h.api.Seen()) != 1 {
		t.Fatalf("a refused note gave %v after %d requests", err, len(h.api.Seen()))
	}
}

func TestAC14AC34TheNoteBodyLimitAndTheAssociationFilledBeforeTheCall(t *testing.T) {
	h := newHubSpot(t)
	h.api.Script(vendortest.Answer{Status: http.StatusCreated, Body: `{"id":"902","properties":{}}`})
	if _, err := h.call("create-note", noteInput(strings.Repeat("a", 65536))); err != nil {
		t.Fatal(err)
	}
	var sent struct {
		Associations []struct {
			Types []map[string]any `json:"types"`
		} `json:"associations"`
	}
	_ = json.Unmarshal(h.api.Seen()[0].Body, &sent)
	if types := sent.Associations[0].Types; len(types) != 1 || types[0]["associationTypeId"] != float64(202) ||
		types[0]["associationCategory"] != "HUBSPOT_DEFINED" {
		t.Fatalf("the note went with %+v", sent.Associations)
	}
	missing := noteInput(noteBody)
	delete(missing[hsProperties].(map[string]any), "hs_timestamp")
	for _, bad := range []map[string]any{noteInput(strings.Repeat("a", 65537)), missing} {
		if _, err := h.call("create-note", bad); err == nil {
			t.Error("a note over the limit or with no timestamp was sent")
		}
	}
	if len(h.api.Seen()) != 1 {
		t.Fatalf("%d requests were sent", len(h.api.Seen()))
	}
}

func TestAC19NoClientSecretOrTokenReachesALogAnEventOrAnError(t *testing.T) {
	h := newHubSpot(t)
	secrets := append(h.tokens.Secrets(hubSpotName, memory.DefaultTenant, hsPerson), hubSpotSecret, hubSpotID, h.code,
		h.state, "canary")
	h.api.Script(vendortest.Answer{Status: http.StatusTooManyRequests, Body: `{"errorType":"RATE_LIMIT"}`})
	_, limited := h.call("get-contact", map[string]any{hsContact: "501"})
	h.oauth.Set(func(s *vendortest.OAuthScript) { s.RejectRefresh = true })
	h.now = h.now.Add(time.Hour)
	_, lapsed := h.call("get-contact", map[string]any{hsContact: "501"})
	if limited == nil || lapsed == nil {
		t.Fatal("the 429 and invalid_grant calls must fail")
	}
	recorded, _ := json.Marshal(h.events)
	if len(h.events) == 0 {
		t.Fatal("the sign-in recorded no event")
	}
	noneIn(t, limited.Error()+lapsed.Error()+h.logs.String()+string(recorded), secrets)
}
