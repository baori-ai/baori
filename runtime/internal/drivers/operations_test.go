package drivers_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

func TestAC93AMissingRightNamesItselfAndKeepsTheRefusalOfTheCloud(t *testing.T) {
	refusal := errors.New("AccessDenied")
	err := error(&drivers.MissingRightError{Right: "rds:ModifyDBCluster", Err: refusal})
	want := "the role of this location is not granted rds:ModifyDBCluster: AccessDenied"
	if err.Error() != want || !errors.Is(err, refusal) {
		t.Fatalf("AC-93 the error reads %q, want %q", err, want)
	}
}

func TestAStopIsWholeOnlyWhenBothHalvesAreDone(t *testing.T) {
	for _, one := range []struct {
		halves drivers.StopHalves
		whole  bool
	}{
		{drivers.StopHalves{Flag: drivers.FlagRaised, Capacity: drivers.CapacityLowered}, true},
		{drivers.StopHalves{Flag: drivers.HalfFailed, Capacity: drivers.CapacityLowered}, false},
		{drivers.StopHalves{Flag: drivers.FlagRaised, Capacity: drivers.HalfFailed}, false},
	} {
		if got := one.halves.Whole(); got != one.whole {
			t.Errorf("the halves %+v read whole %v, want %v", one.halves, got, one.whole)
		}
	}
}
