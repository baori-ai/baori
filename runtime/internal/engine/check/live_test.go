package check_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/check"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestALiveStepWithNoModelOrAnUnsealableMemoryIsRefused(t *testing.T) {
	for _, c := range []struct {
		name string
		step plan.Step
		live check.Live
		want string
	}{
		{"an ai step with no models", plan.Step{Kind: plan.KindAI}, check.Live{}, "is an ai step"},
		{"an ai step with models", plan.Step{Kind: plan.KindAI}, check.Live{Models: true}, ""},
		{"a memory step with no memory to seal", plan.Step{Kind: plan.KindMemory}, check.Live{}, ""},
		{"a code step", plan.Step{Kind: plan.KindCode}, check.Live{}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := check.LiveStep("s", &c.step, c.live)
			if (c.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.want)) {
				t.Errorf("got %v, want %q", err, c.want)
			}
		})
	}
}
