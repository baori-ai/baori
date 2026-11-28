package rest

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Error is a refused or unreached call: the provider, the method and path, the status, the provider's error code, and
// whether the service was not reached or the answer was over the cap. It never holds a token, a query, a request body
// or an answer body.
type Error struct {
	Provider string
	Action   string
	Status   int
	Code     string
	Network  bool
	// TooLarge is the answer cap an answer went over; zero when it did not.
	TooLarge int64
	after    time.Duration
}

func (e *Error) Error() string {
	call := "the " + e.Provider + " call " + strings.TrimSpace(e.Action)
	switch {
	case e.Network:
		return call + " did not reach the service; check the network and the endpoint"
	case e.TooLarge > 0:
		return fmt.Sprintf("%s answered more than %d bytes, which is refused", call, e.TooLarge)
	case e.Code == "":
		return fmt.Sprintf("%s was refused with %d", call, e.Status)
	default:
		return fmt.Sprintf("%s was refused with %d %s", call, e.Status, e.Code)
	}
}

// Retried says whether a call's failure is retried: only a 429 or a 5xx answer. Every other refusal, an unreached
// service and an answer over the cap among them, is final at once.
func Retried(err error) bool {
	var refused *Error
	if !errors.As(err, &refused) || refused.TooLarge > 0 {
		return false
	}
	return refused.Status == http.StatusTooManyRequests || refused.Status >= http.StatusInternalServerError
}

// IsStatus says whether err is a refusal with one of the statuses, as 409 and 412 are for an If-Match that lost.
func IsStatus(err error, statuses ...int) bool {
	var refused *Error
	return errors.As(err, &refused) && slices.Contains(statuses, refused.Status)
}

// IsCode says whether err is a refusal with one of the provider's error codes.
func IsCode(err error, codes ...string) bool {
	var refused *Error
	return errors.As(err, &refused) && slices.Contains(codes, refused.Code)
}

var codeShape = regexp.MustCompile(`^[A-Za-z0-9_.]{1,64}$`)

// codeOf is the error code an answer body names, and nothing else of it: an OAuth error, the Google status, the Azure
// code, or the DigitalOcean id. A code that is not a short identifier is dropped, so no text of the body is kept.
func codeOf(body []byte) string {
	var answer struct {
		Error json.RawMessage `json:"error"`
		ID    string          `json:"id"`
	}
	if json.Unmarshal(body, &answer) != nil {
		return ""
	}
	found := answer.ID
	var oauth string
	var nested struct {
		Code   json.RawMessage `json:"code"`
		Status string          `json:"status"`
	}
	switch {
	case json.Unmarshal(answer.Error, &oauth) == nil:
		found = oauth
	case json.Unmarshal(answer.Error, &nested) == nil && nested.Status != "":
		found = nested.Status
	case json.Unmarshal(answer.Error, &nested) == nil && len(nested.Code) > 0:
		found = strings.Trim(string(nested.Code), `"`)
	}
	return cleanCode(found)
}

// cleanCode keeps a provider's error code only when it is a short identifier, so no other text is kept.
func cleanCode(code string) string {
	if !codeShape.MatchString(code) {
		return ""
	}
	return code
}

// retryAfter is the wait a Retry-After header asks for, in seconds or as an HTTP date; zero when there is none.
func retryAfter(header http.Header, now time.Time) time.Duration {
	value := strings.TrimSpace(header.Get("Retry-After"))
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		return max(time.Duration(seconds)*time.Second, 0)
	}
	at, err := http.ParseTime(value)
	if err != nil {
		return 0
	}
	return max(at.Sub(now), 0)
}
