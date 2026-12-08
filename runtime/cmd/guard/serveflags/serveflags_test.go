package serveflags

import (
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
)

func TestServeReadsItsFlagsWithTheirDefaults(t *testing.T) {
	options, err := Parse(Serve, []string{"--addr=127.0.0.1:9", "--page-size=3"})
	if err != nil || options.Addr != "127.0.0.1:9" || options.PageSize != 3 || options.Mode != engine.ModeFakes ||
		options.Wakes != WakesInside {
		t.Fatalf("got %+v, %v", options, err)
	}
	if _, err := Parse(Serve, []string{"--due"}); err == nil || !strings.Contains(err.Error(), "--parent-pid") {
		t.Fatalf("serve took --due: %v", err)
	}
}

func TestWakeAndScaleReadTheirOwnFlags(t *testing.T) {
	wake, err := Parse(Wake, []string{"--wake={}", "--time-left=14m", "--due"})
	if err != nil || wake.Wake != "{}" || wake.TimeLeft != 14*time.Minute || !wake.Due {
		t.Fatalf("got %+v, %v", wake, err)
	}
	scale, err := Parse(Scale, []string{"--agent=momo", "--input=scale/momo.json"})
	if err != nil || scale.Agent != "momo" || scale.ScaleInput != "scale/momo.json" {
		t.Fatalf("got %+v, %v", scale, err)
	}
	if _, err := Parse(Scale, []string{"--nope"}); err == nil || !strings.Contains(err.Error(), "--agent and --input") {
		t.Fatalf("an unknown flag was taken: %v", err)
	}
}

func TestAnArgumentIsRefused(t *testing.T) {
	if _, err := Parse(Serve, []string{"extra"}); err == nil || !strings.Contains(err.Error(), "takes no arguments") {
		t.Fatalf("an argument was taken: %v", err)
	}
}
