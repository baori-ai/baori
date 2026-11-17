package door

import "time"

// The suffixes of the env keys a rotation reads beside a connection's signing secret: the secret it replaced, and the
// end of the window that secret is still taken in.
const (
	PreviousSuffix = "_PREVIOUS"
	UntilSuffix    = "_PREVIOUS_UNTIL"
)

// Previous is the secret a rotation replaced, read from <key>_PREVIOUS beside the connection's own key, so a previous
// secret only ever verifies its own connection's deliveries. It is taken until <key>_PREVIOUS_UNTIL, a date or an
// RFC 3339 time, passes, and with no end date until it is unset. An end date that does not read ends the window now.
func Previous(env func(string) string, key string, now time.Time) string {
	if key == "" {
		return ""
	}
	previous := env(key + PreviousSuffix)
	until := env(key + UntilSuffix)
	if previous == "" || until == "" {
		return previous
	}
	end, ok := EndOf(until)
	if !ok || !now.Before(end) {
		return ""
	}
	return previous
}

// EndOf reads a rotation's end: an RFC 3339 time, or a date, which ends at the start of that day in UTC.
func EndOf(text string) (time.Time, bool) {
	if at, err := time.Parse(time.RFC3339, text); err == nil {
		return at, true
	}
	at, err := time.Parse(time.DateOnly, text)
	return at, err == nil
}
