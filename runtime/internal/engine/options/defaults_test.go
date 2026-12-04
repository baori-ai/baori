package options_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/options"
)

func TestAC1103EmptyOptionsTakeTheNarrowerDefaults(t *testing.T) {
	filled := options.Options{}.WithDefaults()
	if filled.Workers == nil || filled.Mode != options.ModeFakes || filled.Clock == nil || filled.IDs == nil ||
		filled.Logger == nil {
		t.Errorf("an empty option was left empty: %+v", filled)
	}
	if kept := (options.Options{Mode: options.ModeLive}).WithDefaults(); kept.Mode != options.ModeLive {
		t.Errorf("a mode given was replaced by %q", kept.Mode)
	}
}
