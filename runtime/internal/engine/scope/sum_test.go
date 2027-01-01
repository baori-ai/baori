package scope_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/events"
)

func TestTwoCostsAddUpAndNoneStaysNone(t *testing.T) {
	if got := scope.Sum(nil, nil); got != nil {
		t.Errorf("got %+v, want none", got)
	}
	if got := scope.Sum(&events.Cost{TokensIn: 2}, &events.Cost{TokensIn: 3}); got.TokensIn != 5 {
		t.Errorf("got %+v, want 5 tokens in", got)
	}
}
