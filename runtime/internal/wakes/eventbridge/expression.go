package eventbridge

import (
	"fmt"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

const minutesInHour = 60

func cron(minute, hour, dayOfMonth, dayOfWeek string) string {
	return "cron(" + minute + " " + hour + " " + dayOfMonth + " * " + dayOfWeek + " *)"
}

// Expression is the six-field cron() of a cadence and the zone it is read in, each as scheduler.Next reads the
// cadence: a zone the guard cannot load is UTC there, so it is UTC here.
func Expression(cadence entries.Schedule) (string, string, error) {
	zone := cadence.Zone
	if _, err := time.LoadLocation(zone); err != nil || zone == "" {
		zone = zoneUTC
	}
	if cadence.Cadence == "hourly" || cadence.Cadence == "everyMinutes" {
		return everyMinutes(cadence), zone, nil
	}
	hour, minute := "0", "0"
	if cadence.Hour != nil {
		hour = strconv.Itoa(*cadence.Hour)
	}
	if cadence.Minute != nil {
		minute = strconv.Itoa(*cadence.Minute)
	}
	days, known := dayFields()[cadence.Cadence]
	if !known {
		return "", "", fmt.Errorf("%w: the cadence %q has no cron expression", ErrSettings, cadence.Cadence)
	}
	return cron(minute, hour, days[0], days[1]), zone, nil
}

// dayFields are the day-of-month and day-of-week fields of each cadence that fires at an hour and minute.
func dayFields() map[string][2]string {
	return map[string][2]string{
		"daily": {"*", "?"}, "weekdays": {"?", "MON-FRI"}, "monthlyOnLastDay": {"L", "?"},
		"sundays": {"?", "SUN"}, "mondays": {"?", "MON"}, "tuesdays": {"?", "TUE"}, "wednesdays": {"?", "WED"},
		"thursdays": {"?", "THU"}, "fridays": {"?", "FRI"}, "saturdays": {"?", "SAT"},
	}
}

// everyMinutes fires on each minute of the hour the cadence divides, from minute 0: hourly is every 60.
func everyMinutes(cadence entries.Schedule) string {
	if cadence.Cadence == "hourly" || cadence.Every <= 0 || cadence.Every >= minutesInHour {
		return cron("0", "*", "*", "?")
	}
	return cron("0/"+strconv.Itoa(cadence.Every), "*", "*", "?")
}
