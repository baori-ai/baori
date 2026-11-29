package bind

import "time"

// The kinds an agent author may mark a changeable field with. A text field takes any changed text; a start or end
// field takes only a strict ISO 8601 date-time, and the two name the pair whose order the guard checks.
const (
	KindText  = "text"
	KindStart = "start"
	KindEnd   = "end"
)

// localLayout is a date-time with no offset. With time.RFC3339 it is all a start or end field takes; parsing takes an
// optional fraction of a second after the seconds in both.
const localLayout = "2006-01-02T15:04:05"

// IsTimeKind says a kind marks a start or an end.
func IsTimeKind(kind string) bool {
	return kind == KindStart || kind == KindEnd
}

// IsTime says a value is a strict ISO 8601 date-time string.
func IsTime(value any) bool {
	_, ok := timeOf(value)
	return ok
}

// SameTimeForm says a changed start or end is a strict date-time in the form of the value it replaces: with no offset
// when the proposed value has none, and with an offset (Z or +02:00) when it has one. A write such as Outlook's
// create-event takes a local date-time beside its own timeZone, so an offset it was not proposed with would only fail
// at the write, after the person approved. A proposed value that is no date-time counts as having no offset.
func SameTimeForm(proposed, changed any) bool {
	if !IsTime(changed) {
		return false
	}
	return hasOffset(proposed) == hasOffset(changed)
}

// hasOffset says a value is a date-time read with an offset rather than as a local time.
func hasOffset(value any) bool {
	text, isText := value.(string)
	if !isText {
		return false
	}
	_, err := time.Parse(localLayout, text)
	return err != nil && IsTime(text)
}

// TimePair gives the names marked start and end, and tells whether the marks name exactly one of each.
func TimePair(kinds map[string]string) (string, string, bool) {
	start, end, starts, ends := "", "", 0, 0
	for name, kind := range kinds {
		switch kind {
		case KindStart:
			start, starts = name, starts+1
		case KindEnd:
			end, ends = name, ends+1
		}
	}
	return start, end, starts == 1 && ends == 1
}

// EndAfterStart says the end lies after the start. A value that is no strict date-time cannot be shown to, so it says
// false. A local date-time is read as UTC, so a pair given the same way compares as typed.
func EndAfterStart(start, end any) bool {
	from, fromOK := timeOf(start)
	to, toOK := timeOf(end)
	return fromOK && toOK && to.After(from)
}

func timeOf(value any) (time.Time, bool) {
	text, isText := value.(string)
	if !isText {
		return time.Time{}, false
	}
	for _, layout := range [...]string{localLayout, time.RFC3339} {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}
