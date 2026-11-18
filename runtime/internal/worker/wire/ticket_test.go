package wire_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

func TestAC116ASlowCallCarriesItsTicketAndAParkedAnswerReadsBack(t *testing.T) {
	deadline := time.Date(2026, 11, 18, 13, 0, 0, 0, time.UTC)
	req := wire.ExecuteRequest{Path: "verify", Ticket: &wire.Ticket{URL: "https://door/tickets/t", Deadline: deadline}}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var back wire.ExecuteRequest
	if err := json.Unmarshal(data, &back); err != nil || back.Ticket == nil || !back.Ticket.Deadline.Equal(deadline) {
		t.Fatalf("the ticket did not round trip: %s %v", data, err)
	}
	quick, _ := json.Marshal(wire.ExecuteRequest{Path: "q"})
	if string(quick) != `{"agent":"","path":"q","context":null,"attempt":0}` {
		t.Errorf("a quick call carries no ticket: %s", quick)
	}
	var parked, value wire.ExecuteResponse
	_ = json.Unmarshal([]byte(`{"parked":true}`), &parked)
	_ = json.Unmarshal([]byte(`{"output":{"a":1}}`), &value)
	if !parked.Parked || parked.Output != nil || value.Parked {
		t.Errorf("parked %+v value %+v", parked, value)
	}
}
