package signals

import (
	"fmt"
	"time"
)

// Week is the ISO week label a weekly row is kept under, such as 2026-W47, in the time's own zone.
func Week(at time.Time) string {
	year, week := at.ISOWeek()
	return fmt.Sprintf("%04d-W%02d", year, week)
}
