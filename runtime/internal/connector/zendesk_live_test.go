package connector_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

func TestAC13GetTicketReturnsTheTicketWithItsDeclaredDataClassesOnTheAccountsHost(t *testing.T) {
	z := newZendesk(t)
	z.api.Script(vendortest.Answer{Body: ticketJSON})
	output, err := z.call("get-ticket", map[string]any{ticketIDField: float64(1)})
	if err != nil || output.(map[string]any)["ticket"].(map[string]any)["subject"] != "Order arrived damaged" {
		t.Fatalf("get-ticket gave %v %v", output, err)
	}
	seen := z.api.Seen()[0]
	if seen.Host != zendeskSite || seen.Path != "/api/v2/tickets/1" || z.sentQuery(0).Get("include") != "users" ||
		seen.Header.Get("Authorization") != "Bearer "+z.access {
		t.Fatalf("get-ticket sent %+v", seen)
	}
	tool, _ := z.executor.Tools.Find(zendeskName + "/get-ticket")
	var shape struct {
		Properties struct {
			Ticket struct {
				Properties map[string]struct {
					DataClass string `json:"dataClass"`
				} `json:"properties"`
			} `json:"ticket"`
		} `json:"properties"`
	}
	_ = json.Unmarshal(tool.Output, &shape)
	if shape.Properties.Ticket.Properties["subject"].DataClass != "personal" ||
		shape.Properties.Ticket.Properties["status"].DataClass != "internal" {
		t.Fatalf("the ticket fields carry %+v", shape.Properties.Ticket.Properties)
	}
}

func TestAC14CommentsComeAHundredAtATimeOldestFirstAndTheCursorGivesTheRest(t *testing.T) {
	z := newZendesk(t)
	first := make([]string, 100)
	for at := range first {
		first[at] = fmt.Sprintf(`{"id":%d,"body":"Example %d"}`, at+1, at+1)
	}
	z.api.Script(
		vendortest.Answer{Body: `{"comments":[` + strings.Join(first, ",") + `],"meta":{"has_more":true,` +
			`"after_cursor":"c100"}}`},
		vendortest.Answer{Body: `{"comments":[{"id":101,"body":"Example 101"}],"meta":{"has_more":false,` +
			`"after_cursor":null}}`},
	)
	page, err := z.call("list-ticket-comments", map[string]any{ticketIDField: float64(1), "page[size]": float64(100)})
	if err != nil {
		t.Fatal(err)
	}
	meta := page.(map[string]any)["meta"].(map[string]any)
	if len(page.(map[string]any)["comments"].([]any)) != 100 || meta["after_cursor"] != nextCursor {
		t.Fatalf("the first page gave %v", meta)
	}
	rest, err := z.call("list-ticket-comments", map[string]any{ticketIDField: float64(1), "page[after]": nextCursor})
	if err != nil || rest.(map[string]any)["comments"].([]any)[0].(map[string]any)["id"] != float64(101) {
		t.Fatalf("the next page gave %v %v", rest, err)
	}
	if z.sentQuery(0).Get("page[size]") != "100" || z.sentQuery(1).Get("page[after]") != nextCursor ||
		len(z.api.Seen()) != 2 {
		t.Fatal("the cursor was not sent as Zendesk takes it, or more pages were read than asked")
	}
}

func TestAC15ACallerWhoIsNotAnAgentGetsTheCataloguedErrorNotTheVendorBody(t *testing.T) {
	z := newZendesk(t)
	refused := `{"error":"Forbidden","description":"vendor-words"}`
	z.api.Script(vendortest.Answer{Status: http.StatusForbidden, Body: refused})
	_, err := z.call("list-ticket-comments", map[string]any{ticketIDField: float64(1)})
	if !errors.Is(err, connector.ErrSignIn) || strings.Contains(err.Error(), "vendor-words") {
		t.Fatalf("a 403 gave %v", err)
	}
}

func TestAC16SearchSendsTypeTicketFirstWithEachFilterAsItsOwnTermNewestFirst(t *testing.T) {
	z := newZendesk(t)
	z.api.Script(vendortest.Answer{Body: `{"results":[],"count":0,"next_page":null}`})
	_, err := z.call("search-tickets", map[string]any{
		"status": openStatus, "requester": "customer@example.com", textField: "damaged box",
		"created_since": "2026-01-01", "updated_since": "2026-01-02",
	})
	if err != nil {
		t.Fatal(err)
	}
	query := z.sentQuery(0)
	want := "type:ticket created>2026-01-01 requester:customer@example.com status:open damaged box updated>2026-01-02"
	if query.Get("query") != want || query.Get("sort_by") != "created_at" || query.Get("sort_order") != "desc" ||
		query.Has("status") || query.Has(textField) {
		t.Fatalf("the search sent %v", query)
	}
}

func TestAC17AnInputCarryingQuerySyntaxIsRefusedBeforeAnyRequest(t *testing.T) {
	z := newZendesk(t)
	for _, input := range []map[string]any{
		{textField: "type:user"},
		{textField: `say "hi"`},
		{textField: "<b>"},
		{textField: "-solved"},
		{"requester": "a@example.com type:user"},
		{statusField: "deleted"},
		{"query": "type:user"},
	} {
		if _, err := z.call("search-tickets", input); err == nil {
			t.Errorf("%v was sent", input)
		}
	}
	if len(z.api.Seen()) != 0 {
		t.Fatalf("%d requests reached Zendesk", len(z.api.Seen()))
	}
}

func TestAC18SearchGivesNoneAFullPageAndAtTheCapSaysMoreExist(t *testing.T) {
	z := newZendesk(t)
	full := strings.TrimSuffix(strings.Repeat(`{"id":1},`, 100), ",")
	z.api.Script(
		vendortest.Answer{Body: `{"results":[],"count":0,"next_page":null}`},
		vendortest.Answer{Body: `{"results":[` + full + `],"count":100,"next_page":null}`},
		vendortest.Answer{Body: `{"results":[` + full + `],"count":1500,"next_page":null}`},
	)
	counts := []int{}
	for _, page := range []float64{1, 1, 10} {
		output, err := z.call("search-tickets", map[string]any{"page": page})
		if err != nil {
			t.Fatal(err)
		}
		answer := output.(map[string]any)
		counts = append(counts, len(answer["results"].([]any)), int(answer["count"].(float64)))
	}
	if !slices.Equal(counts, []int{0, 0, 100, 100, 100, 1500}) {
		t.Fatalf("the pages gave %v", counts)
	}
	if _, err := z.call("search-tickets", map[string]any{"page": float64(11)}); err == nil || len(z.api.Seen()) != 3 {
		t.Fatal("a page past the 1000-result cap must be refused before any request")
	}
}

func TestAC19ACommentWithNoPublicFlagIsAnInternalNoteAndPublicTrueIsAReply(t *testing.T) {
	z := newZendesk(t)
	z.api.Script(vendortest.Answer{Body: `{"ticket":{"id":1}}`}, vendortest.Answer{Body: `{"ticket":{"id":1}}`})
	for _, public := range []any{nil, true} {
		comment := map[string]any{bodyField: "An example note."}
		if public != nil {
			comment["public"] = public
		}
		if _, err := z.call("add-comment", map[string]any{
			ticketIDField: float64(1), ticketField: map[string]any{commentField: comment},
		}); err != nil {
			t.Fatal(err)
		}
	}
	for at, want := range []string{`"public":false`, `"public":true`} {
		seen := z.api.Seen()[at]
		if seen.Method != http.MethodPut || seen.Path != "/api/v2/tickets/1" || !strings.Contains(string(seen.Body), want) {
			t.Fatalf("comment %d sent %s %s %s", at, seen.Method, seen.Path, seen.Body)
		}
	}
}

func TestAC23AStatusOutsideTheConnectionsSetIsRefusedBeforeAnyRequest(t *testing.T) {
	z := newZendesk(t)
	if _, err := z.call("update-status", map[string]any{
		ticketIDField: float64(1), ticketField: map[string]any{statusField: "closed"},
	}); err == nil || len(z.api.Seen()) != 0 {
		t.Fatalf("a status outside the set gave %v with %d requests", err, len(z.api.Seen()))
	}
	z.api.Script(vendortest.Answer{Body: `{"ticket":{"id":1,"status":"solved"}}`})
	if _, err := z.call("update-status", map[string]any{
		ticketIDField: float64(1), ticketField: map[string]any{statusField: "solved"},
	}); err != nil || z.api.Seen()[0].Path != "/api/v2/tickets/1.json" {
		t.Fatalf("a status inside the set gave %v", err)
	}
}

func TestAC25UpdatingAClosedTicketGivesAClearErrorWithNoVendorBody(t *testing.T) {
	z := newZendesk(t)
	refused := `{"error":"RecordInvalid","details":"vendor-words"}`
	z.api.Script(vendortest.Answer{Status: http.StatusUnprocessableEntity, Body: refused})
	_, err := z.call("update-status", map[string]any{
		ticketIDField: float64(2), ticketField: map[string]any{statusField: openStatus},
	})
	if err == nil || !strings.Contains(err.Error(), "answered 422") || strings.Contains(err.Error(), "vendor-words") {
		t.Fatalf("a closed ticket gave %v", err)
	}
}

func TestAC26AWriteWhoseAnswerIsLostIsNotSentAgain(t *testing.T) {
	z := newZendesk(t)
	z.api.Script(vendortest.Answer{Execute: true, Drop: true})
	_, err := z.call("add-comment", map[string]any{
		ticketIDField: float64(1), ticketField: map[string]any{commentField: map[string]any{bodyField: "Once."}},
	})
	if err == nil || len(z.api.Seen()) != 1 || z.api.Executed() != 1 {
		t.Fatalf("a lost write gave %v after %d requests", err, len(z.api.Seen()))
	}
}
