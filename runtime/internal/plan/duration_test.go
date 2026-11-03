package plan_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestParseDurationReadsEveryUnit(t *testing.T) {
	cases := []struct {
		text string
		want time.Duration
	}{
		{"250ms", 250 * time.Millisecond},
		{"5s", 5 * time.Second},
		{"10m", 10 * time.Minute},
		{"4h", 4 * time.Hour},
		{"2d", 48 * time.Hour},
		{"1w", 168 * time.Hour},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			got, err := plan.ParseDuration(tc.text)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if got.Value != tc.want {
				t.Errorf("got %v, want %v", got.Value, tc.want)
			}
		})
	}
}

func TestParseDurationRefusesBadInput(t *testing.T) {
	cases := []struct {
		name string
		text string
	}{
		{"no unit", "5"},
		{"unknown unit", "5y"},
		{"negative", "-5s"},
		{"empty", ""},
		{"too long", "99999999999999d"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := plan.ParseDuration(tc.text); err == nil {
				t.Errorf("got no error for %q", tc.text)
			}
		})
	}
}

func TestDurationMarshalsAsItWasWritten(t *testing.T) {
	d, err := plan.ParseDuration("2d")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	got, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(got) != `"2d"` {
		t.Errorf("got %s, want %q", got, "2d")
	}
}
