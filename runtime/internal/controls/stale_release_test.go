package controls_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// TestAC86APageOpenedBeforeAStopNeverUndoesOrReleasesIt presses the undo and the release of held runs from a page that
// read the state before the emergency stop now in force: both are refused, and the stop stands with its runs held.
func TestAC86APageOpenedBeforeAStopNeverUndoesOrReleasesIt(t *testing.T) {
	made, ran := service(t, memory.New())
	if err := apply(t, made, store.ControlEmergencyStop); err != nil {
		t.Fatal(err)
	}
	read, err := made.State()
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{store.ControlUndoEmergencyStop, store.ControlEmergencyStop} {
		if err := apply(t, made, action); err != nil {
			t.Fatal(err)
		}
	}
	for _, old := range []controls.Request{
		{Action: store.ControlUndoEmergencyStop, Who: operator, Revision: read.Revision},
		{Action: store.ControlRelease, Who: operator, Revision: -1, Runs: []string{"run_1"}},
	} {
		if _, err := made.Apply(old); err == nil {
			t.Errorf("AC-86 %s from an older page was taken", old.Action)
		}
	}
	held, err := made.State()
	if err != nil || held.Action != store.ControlEmergencyStop || ran.released != 0 {
		t.Fatalf("AC-86 the state is %+v (%v) and %d releases ran", held, err, ran.released)
	}
}
