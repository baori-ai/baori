package slice_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
)

const lanesBounds = "lanes must be a whole number from 1 to 8"

func dialsFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "slice-policy.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func dialed(field string, value any) string {
	return fmt.Sprintf(`{"contract_version":"1",%q:%v}`, field, value)
}

// TestAC56EachDialIsUsedInItsBoundsAndRefusedByNamePastThem reads each dial at its bounds, just under and just over,
// and holds the guard's own reader to the verdict of the contract's schema.
//
// @obligation AC-56
func TestAC56EachDialIsUsedInItsBoundsAndRefusedByNamePastThem(t *testing.T) {
	schema, err := contract.New(contract.Writer)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		field     string
		low, high int
		used      func(slice.Standard) int
	}{
		{"lanes", 1, 8, func(s slice.Standard) int { return s.Lanes }},
		{"checkpoint_seconds", 5, 60, func(s slice.Standard) int { return int(s.Every / time.Second) }},
		{"slice_seconds", 45, 840, func(s slice.Standard) int { return int(s.Slice / time.Second) }},
	}
	for _, c := range cases {
		for _, value := range []int{c.low, c.high} {
			text := dialed(c.field, value)
			got, err := slice.ReadDials(dialsFile(t, text))
			if err = errors.Join(err, schema.CheckBytes("slice-policy", "", []byte(text))); err != nil || c.used(got) != value {
				t.Errorf("%s gave %+v (%v)", text, got, err)
			}
		}
		bounds := fmt.Sprintf("%s must be a whole number from %d to %d", c.field, c.low, c.high)
		for _, value := range []int{c.low - 1, c.high + 1} {
			text := dialed(c.field, value)
			_, err := slice.ReadDials(dialsFile(t, text))
			byContract := schema.CheckBytes("slice-policy", "", []byte(text))
			if err == nil || !strings.Contains(err.Error(), bounds) || byContract == nil {
				t.Errorf("%s gave %v, the contract says %v, want its name and bounds", text, err, byContract)
			}
		}
	}
}

// @obligation AC-56
func TestAC56AnUnknownFieldAWrongTypeAndABrokenFileAreRefusedByName(t *testing.T) {
	cases := map[string]string{
		dialed("lanes", `"4"`):          lanesBounds,
		dialed("lanes", "4.5"):          lanesBounds,
		dialed("lanes", "null"):         lanesBounds,
		dialed("Lanes", 4):              `"Lanes" is no field of a slice policy`,
		dialed("command", `"make"`):     `"command" is no field of a slice policy`,
		`{"lanes":4}`:                   `contract_version must be "1"`,
		`[]`:                            "one JSON object",
		`null`:                          "one JSON object",
		dialed("lanes", 4) + `{}`:       "nothing after it",
		`{` + strings.Repeat(" ", 5000): "at most 4096 bytes",
	}
	for text, want := range cases {
		if _, err := slice.ReadDials(dialsFile(t, text)); !errors.Is(err, slice.ErrDials) ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("%.40s gave %v, want %q", text, err, want)
		}
	}
	if _, err := slice.ReadDials(t.TempDir()); !errors.Is(err, slice.ErrDials) {
		t.Errorf("a folder in the file's place gave %v", err)
	}
}

// @obligation AC-57
func TestAC57NoFileGivesSixtySecondsAndFourLanes(t *testing.T) {
	for _, path := range []string{"", filepath.Join(t.TempDir(), "none.json")} {
		got, err := slice.ReadDials(path)
		if err != nil || got.Every != time.Minute || got.Lanes != 4 || got.Slice != 0 {
			t.Errorf("%q gave %+v (%v)", path, got, err)
		}
	}
}

func TestAPlansProfileKeepsItsOwnPaceOnTheHostsLanes(t *testing.T) {
	host := slice.Standard{Every: 30 * time.Second, Lanes: 6, Slice: 10 * time.Minute}
	if got := host.ForPlan(""); got != slice.Policy(host) {
		t.Errorf("no profile gave %+v", got)
	}
	want := slice.Standard{Every: 5 * time.Second, Lanes: 6, Slice: 45 * time.Second}
	if got := host.ForPlan(slice.ProfileTestFast); got != slice.Policy(want) {
		t.Errorf("test-fast gave %+v, want %+v", got, want)
	}
}
