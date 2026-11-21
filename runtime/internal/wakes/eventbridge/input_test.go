package eventbridge_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
)

// The layer 2 emulator showed the scheduler fills only the literal context attribute, so an input that escapes its
// angle brackets reached the target with the attribute unfilled.
func TestTheTargetInputCarriesTheLiteralScheduledTimeAttribute(t *testing.T) {
	input := eventbridge.Input(wakes.Payload{Kind: wakes.KindSweep, Name: "expire-a1", At: eventbridge.ScheduledTime})
	if !strings.Contains(input, `"at":"<aws.scheduler.scheduled-time>"`) || strings.Contains(input, `\`+"u003c") {
		t.Fatalf("the input %s does not carry the literal attribute", input)
	}
}
