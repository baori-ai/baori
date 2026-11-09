package grant_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	read = "read"
	shop = "shop"
)

func TestAc8ReadAndWriteAreSeparateGrantsAndNoBlockGrantsNothing(t *testing.T) {
	cases := []struct {
		name       string
		grants     []string
		connection string
		access     string
		refused    bool
	}{
		{"no connection", nil, "", read, false},
		{"granted", []string{"shop:read"}, shop, read, false},
		{"no block", nil, shop, read, true},
		{"write does not cover read", []string{"shop:write"}, shop, read, true},
		{"read does not cover write", []string{"shop:read"}, shop, plan.AccessWrite, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &plan.Plan{Agent: "refund", Connections: tc.grants}
			s := &plan.Step{Tool: "lookup-order", Connection: tc.connection, Access: tc.access}
			err := grant.Refusal(p, s)
			if errors.Is(err, grant.ErrNotGranted) != tc.refused {
				t.Errorf("refused must be %v, got %v", tc.refused, err)
			}
		})
	}
}
