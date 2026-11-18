package approvers

import (
	"maps"
	"slices"
	"testing"
)

func TestTD01M6KW9YJMAc40HoldingNamesEachPersonWithTheRoleAndTheirChannels(t *testing.T) {
	held, err := written(t, file).Holding("finance")
	if err != nil || !slices.Equal(slices.Sorted(maps.Keys(held)), []string{"maya"}) ||
		held["maya"]["slack"] != "U02FINANCE1" {
		t.Fatalf("got %v and %v, want maya with her Slack id", held, err)
	}
	if held, err := written(t, "{").Holding("finance"); err == nil || len(held) != 0 {
		t.Errorf("an unreadable file gave %v and %v, want nobody and its error", held, err)
	}
}
