package bind_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/bind"
)

const (
	laterLocal = "2026-11-24T14:00:00"
	laterUTC   = "2026-11-24T14:00:00Z"
)

func TestSameTimeFormKeepsTheProposedForm(t *testing.T) {
	cases := []struct {
		name     string
		proposed any
		changed  any
		want     bool
	}{
		{"local over local", proposedAt, laterLocal, true},
		{"local with a fraction over local", proposedAt, "2026-11-24T14:00:00.5", true},
		{"Z over local", proposedAt, laterUTC, false},
		{"offset over local", proposedAt, "2026-11-24T14:00:00+02:00", false},
		{"offset over offset", "2026-11-24T10:00:00+01:00", "2026-11-24T14:00:00+02:00", true},
		{"Z over offset", "2026-11-24T10:00:00+01:00", laterUTC, true},
		{"local over offset", "2026-11-24T10:00:00Z", laterLocal, false},
		{"local over no proposed time", nil, laterLocal, true},
		{"offset over no proposed time", nil, laterUTC, false},
		{"no date-time", proposedAt, "tomorrow", false},
		{"a number", proposedAt, 20261124, false},
	}
	for _, c := range cases {
		if got := bind.SameTimeForm(c.proposed, c.changed); got != c.want {
			t.Errorf("%s: SameTimeForm(%v, %v) = %v, want %v", c.name, c.proposed, c.changed, got, c.want)
		}
	}
}
