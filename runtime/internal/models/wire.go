package models

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// Message is the one user message a driver sends: the step input as JSON and, on a retry, the schema error of the
// answer before it.
func (r Request) Message() (string, error) {
	input, err := json.Marshal(r.Input)
	if err != nil {
		return "", fmt.Errorf("the step input cannot be sent: %w", err)
	}
	content := "The input, as JSON:\n" + string(input)
	if r.Quote != "" {
		content += "\n\nYour last answer did not match the schema: " + r.Quote + "\nAnswer again, matching it."
	}
	return content, nil
}

// RetryAfter reads a provider's retry-after header as seconds; one that is missing or unreadable waits no time.
func RetryAfter(header http.Header) time.Duration {
	seconds, err := strconv.ParseFloat(header.Get("retry-after"), 64)
	if err != nil || seconds < 0 {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}
