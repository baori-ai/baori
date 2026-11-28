package wakes_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

const keyedRun = "run_01M8HT3D7RWRDKE506V8H6E9JV"

func keyedTime() time.Time {
	return time.Date(2026, 11, 28, 12, 0, 0, 0, time.FixedZone("CET", 3600))
}

// @obligation AC-1
func TestAC1ABranchNameGivesBackItsRunGroupAndBranchFromTheNameAlone(t *testing.T) {
	cases := []struct {
		name   string
		key    wakes.BranchKey
		number int
	}{
		{"the first branch", wakes.BranchKey{Run: keyedRun, Group: "refund.checks", Branch: 0}, 0},
		{"the sixteenth branch", wakes.BranchKey{Run: keyedRun, Group: "refund.checks", Branch: 15}, 15},
		{"a long group path", wakes.BranchKey{Run: keyedRun, Group: strings.Repeat("deep.", 40), Branch: 3}, 3},
		{"a run id with hyphens", wakes.BranchKey{Run: "run-a-b", Group: "g", Branch: 2}, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wake, err := wakes.ForBranch(tc.key, keyedTime())
			if err != nil {
				t.Fatal(err)
			}
			got, ok := wakes.BranchOf(wake.Name)
			want := wakes.Keyed{Run: tc.key.Run, Path: wakes.PathKey(tc.key.Group), Number: tc.number}
			if !ok || got != want {
				t.Fatalf("BranchOf(%q) = %+v, %v, want %+v", wake.Name, got, ok, want)
			}
			utc := wake.At.Equal(keyedTime()) && wake.At.Location() == time.UTC
			if wake.Kind != wakes.KindSweep || wake.Step != nil || !utc {
				t.Fatalf("got %+v, want a UTC sweep wake with no step key", wake)
			}
		})
	}
}

// @obligation AC-1
func TestAC1AWaitDeadlineNameGivesBackItsRunStepAndAttemptFromTheNameAlone(t *testing.T) {
	cases := []struct {
		name string
		step wakes.StepKey
	}{
		{"the first attempt", wakes.StepKey{Run: keyedRun, Path: "refund.awaitPayment", Attempt: 1}},
		{"a later attempt", wakes.StepKey{Run: keyedRun, Path: "refund.awaitPayment", Attempt: 12}},
		{"a long step path", wakes.StepKey{Run: keyedRun, Path: strings.Repeat("loop/r1.", 30), Attempt: 2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wake, err := wakes.ForWaitDeadline(tc.step, keyedTime())
			if err != nil {
				t.Fatal(err)
			}
			got, ok := wakes.WaitDeadlineOf(wake.Name)
			want := wakes.Keyed{Run: tc.step.Run, Path: wakes.PathKey(tc.step.Path), Number: tc.step.Attempt}
			if !ok || got != want || wake.Step != nil || wake.Kind != wakes.KindSweep {
				t.Fatalf("got %+v from %+v, %v, want %+v", got, wake, ok, want)
			}
		})
	}
}

// @obligation AC-1
func TestAC1AKeyedNameStaysUnderTheNameLimitAndParsesAsAWake(t *testing.T) {
	branch, err := wakes.ForBranch(wakes.BranchKey{Run: keyedRun, Group: "g", Branch: 999_999_999}, keyedTime())
	if err != nil {
		t.Fatal(err)
	}
	deadline, err := wakes.ForWaitDeadline(wakes.StepKey{Run: keyedRun, Path: "s", Attempt: 999_999_999}, keyedTime())
	if err != nil {
		t.Fatal(err)
	}
	for _, wake := range []wakes.Wake{branch, deadline} {
		payload := `{"kind":"sweep","name":"` + wake.Name + `","at":"2026-11-28T11:00:00Z"}`
		if len(wake.Name) > wakes.NameLimit {
			t.Errorf("%q is %d characters, want at most %d", wake.Name, len(wake.Name), wakes.NameLimit)
		}
		if _, err := wakes.Parse([]byte(payload)); err != nil {
			t.Errorf("%q does not parse as a wake: %v", wake.Name, err)
		}
	}
}

// @obligation AC-1
func TestAC1AKeyedNameNeverCollidesWithDeliverContinueOrRouteNames(t *testing.T) {
	branch, _ := wakes.ForBranch(wakes.BranchKey{Run: keyedRun, Group: "g", Branch: 1}, keyedTime())
	deadline, _ := wakes.ForWaitDeadline(wakes.StepKey{Run: keyedRun, Path: "g", Attempt: 1}, keyedTime())
	others := []string{
		wakes.DeliveryWake(keyedRun, 1, keyedTime()).Name,
		wakes.ForContinue(keyedRun, keyedTime()).Name,
		wakes.ForTicket(keyedRun, "g", 1, keyedTime()).Name,
		wakes.ForCheckBack(keyedRun, "g", 1, keyedTime()).Name,
		wakes.ForPark(keyedRun, keyedTime()).Name,
		wakes.RouteName(entries.Route{Kind: "schedule", Address: "daily"}),
		wakes.DailyName,
	}
	for _, other := range others {
		if _, ok := wakes.BranchOf(other); ok {
			t.Errorf("BranchOf read %q as a branch wake", other)
		}
		if _, ok := wakes.WaitDeadlineOf(other); ok {
			t.Errorf("WaitDeadlineOf read %q as a wait-deadline wake", other)
		}
	}
	for _, mine := range []string{branch.Name, deadline.Name} {
		if _, _, ok := wakes.DeliveryOf(mine); ok || strings.HasPrefix(mine, wakes.RoutePrefix) {
			t.Errorf("%q reads as a delivery or route wake", mine)
		}
	}
	if _, ok := wakes.BranchOf(deadline.Name); ok {
		t.Errorf("BranchOf read the wait-deadline name %q", deadline.Name)
	}
	if _, ok := wakes.WaitDeadlineOf(branch.Name); ok {
		t.Errorf("WaitDeadlineOf read the branch name %q", branch.Name)
	}
}

func TestAKeyedWakeIsRefusedWhenItsNameCannotBeReadBack(t *testing.T) {
	cases := []struct {
		name  string
		build func() (wakes.Wake, error)
	}{
		{"a negative branch", func() (wakes.Wake, error) {
			return wakes.ForBranch(wakes.BranchKey{Run: keyedRun, Group: "g", Branch: -1}, keyedTime())
		}},
		{"an attempt of 0", func() (wakes.Wake, error) {
			return wakes.ForWaitDeadline(wakes.StepKey{Run: keyedRun, Path: "s"}, keyedTime())
		}},
		{"an empty run id", func() (wakes.Wake, error) {
			return wakes.ForBranch(wakes.BranchKey{Group: "g"}, keyedTime())
		}},
		{"a run id too long", func() (wakes.Wake, error) {
			return wakes.ForBranch(wakes.BranchKey{Run: strings.Repeat("r", 50), Group: "g"}, keyedTime())
		}},
		{"a run id with a slash", func() (wakes.Wake, error) {
			return wakes.ForWaitDeadline(wakes.StepKey{Run: "run/x", Path: "s", Attempt: 1}, keyedTime())
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if wake, err := tc.build(); !errors.Is(err, wakes.ErrKeyedName) {
				t.Fatalf("got %+v, %v, want ErrKeyedName", wake, err)
			}
		})
	}
}

func TestANameThatIsNotAKeyedWakeIsNotReadAsOne(t *testing.T) {
	cases := []string{
		"branch-",
		"branch-" + keyedRun,
		"branch-" + keyedRun + "-0123456789ab",
		"branch-" + keyedRun + "-0123456789ab-01",
		"branch-" + keyedRun + "-0123456789AB-1",
		"branch-" + keyedRun + "-0123456789ab-+1",
		"branch--0123456789ab-1",
		"branch-" + strings.Repeat("r", 60) + "-0123456789ab-1",
		"waitdue-" + keyedRun + "-0123456789ab-0",
	}
	for _, name := range cases {
		_, branch := wakes.BranchOf(name)
		_, deadline := wakes.WaitDeadlineOf(name)
		if branch || deadline {
			t.Errorf("%q was read as a keyed wake", name)
		}
	}
}
