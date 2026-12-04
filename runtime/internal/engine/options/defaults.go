package options

import (
	"cmp"
	"log/slog"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/engine/workerset"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// The modes a guard runs in.
const ModeFakes, ModeLive = "fakes", "live"

// WithDefaults gives the options with the narrower default for every one left empty.
func (filled Options) WithDefaults() Options {
	if filled.Workers == nil {
		filled.Workers = workerset.New("", filled.Worker)
	}
	filled.Mode = cmp.Or(filled.Mode, ModeFakes)
	filled.Clock = cmp.Or[seams.Clock](filled.Clock, scheduler.SystemClock{})
	filled.IDs = cmp.Or[seams.IDs](filled.IDs, stepplan.RandomIDs{})
	filled.Logger = cmp.Or(filled.Logger, slog.Default())
	return filled
}
