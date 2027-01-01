package approvers

import "testing"

func TestAC155ATeamIsReachedAtItsPeoplesAddressesToo(t *testing.T) {
	held, err := written(t, `{"format":1,"people":{"maya":{"roles":["finance"],"channels":{"slack":"U02"},`+
		`"emails":{"mail":"maya@shop.example"}}}}`).Holding("finance")
	if err != nil || held["maya"]["mail"] != "maya@shop.example" || held["maya"]["slack"] != "U02" {
		t.Fatalf("got %v and %v, want maya with her Slack id and her address", held, err)
	}
}
