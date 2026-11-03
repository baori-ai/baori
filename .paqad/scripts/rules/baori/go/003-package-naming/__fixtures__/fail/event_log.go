package event_log

// Append adds one line.
func Append(lines []string, line string) []string {
	return append(lines, line)
}
