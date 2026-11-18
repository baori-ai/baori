package check

import (
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Live is what a live guard has to run a step with.
type Live struct {
	Models bool
	Memory *memorystep.Store
	Tools  *connections.Tools
}

// LiveStep refuses what only a live run cannot do: an ai step with no models, a memory it cannot seal, and a
// connector tool planned as a read that tools.json pins as a write.
func LiveStep(path string, s *plan.Step, live Live) error {
	if s.Kind == plan.KindAI && !live.Models {
		return fmt.Errorf("step %s is an ai step, which is not supported by this guard yet in live mode", path)
	}
	if s.Kind == plan.KindMemory {
		if err := memorystep.Unsealable(live.Memory, path, s); err != nil {
			return err
		}
	}
	if err := grant.ReadPinnedAsWrite(live.Tools, s); err != nil {
		return fmt.Errorf("step %s: %w", path, err)
	}
	return nil
}
