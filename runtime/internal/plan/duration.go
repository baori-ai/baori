package plan

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"time"
)

const (
	day  = 24 * time.Hour
	week = 7 * day
)

// Duration is a contract duration such as 5s, 10m or 2d: the parsed value and its text as written in the plan.
type Duration struct {
	Value time.Duration
	Text  string
}

// ParseDuration reads the contract pattern: digits followed by ms, s, m, h, d or w.
func ParseDuration(text string) (Duration, error) {
	parts := regexp.MustCompile(`^(\d+)(ms|s|m|h|d|w)$`).FindStringSubmatch(text)
	if parts == nil {
		return Duration{}, fmt.Errorf("duration %q does not match the contract, write digits then ms, s, m, h, d or w", text)
	}
	count, err := strconv.ParseInt(parts[1], 10, 32)
	if err != nil {
		return Duration{}, fmt.Errorf("duration %q is too long: %w", text, err)
	}
	unit := map[string]time.Duration{
		"ms": time.Millisecond, "s": time.Second, "m": time.Minute, "h": time.Hour, "d": day, "w": week,
	}[parts[2]]
	return Duration{Value: time.Duration(count) * unit, Text: text}, nil
}

// IsZero tells whether the duration was absent from the plan.
func (d Duration) IsZero() bool {
	return d.Text == ""
}

// MarshalJSON writes the duration as it was written in the plan.
func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.Text)
}

// UnmarshalJSON parses the contract pattern.
func (d *Duration) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return fmt.Errorf("a duration must be a string: %w", err)
	}
	parsed, err := ParseDuration(text)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}
