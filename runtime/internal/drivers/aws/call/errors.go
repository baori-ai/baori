package call

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Error is a refused or unreached call: the status, the AWS error code, the action, the service and the region the
// request was signed for, never a value sent.
type Error struct {
	Status  int
	Code    string
	Action  string
	Network bool
	Service string
	Region  string
}

func (e *Error) Error() string {
	call := "the AWS call " + strings.TrimSpace(e.Action)
	if e.Service != "" {
		call += " to " + e.Service + " signed for " + e.Region
	}
	if e.Network {
		return call + " did not reach the service"
	}
	return fmt.Sprintf("%s was refused with %d %s", call, e.Status, e.Code)
}

// throttles are the error codes AWS services answer a throttled call with, whatever its status.
func throttles() []string {
	return []string{
		"Throttling", "ThrottlingException", "ThrottledException", "TooManyRequestsException",
		"ProvisionedThroughputExceededException", "RequestLimitExceeded", "RequestThrottled",
		"RequestThrottledException", "SlowDown",
	}
}

// Retried says whether a call's failure is one that is retried: throttling, a server error or an unreached service.
// Every other refusal, a 4xx among them, is final at once.
func Retried(err error) bool {
	var refused *Error
	if !errors.As(err, &refused) {
		return false
	}
	return refused.Network || refused.Status == http.StatusTooManyRequests ||
		refused.Status >= http.StatusInternalServerError || slices.Contains(throttles(), refused.Code)
}

// Is says whether err is a refusal with one of the codes.
func Is(err error, codes ...string) bool {
	var refused *Error
	return errors.As(err, &refused) && slices.Contains(codes, refused.Code)
}

// IsStatus says whether err is a refusal with the status.
func IsStatus(err error, status int) bool {
	var refused *Error
	return errors.As(err, &refused) && refused.Status == status
}

// Retry is the backoff: Attempts in all, waiting Base doubled each time up to Ceiling, each wait drawn by Jitter.
type Retry struct {
	Attempts int
	Base     time.Duration
	Ceiling  time.Duration
	// Jitter draws the wait from the capped exponential; nil is full jitter, a uniform draw from zero to the cap.
	Jitter func(capped time.Duration) time.Duration
}

// The default backoff.
const (
	DefaultAttempts = 5
	DefaultBase     = 100 * time.Millisecond
	DefaultCeiling  = 5 * time.Second
)

func (r Retry) filled() Retry {
	if r.Attempts <= 0 {
		r.Attempts = DefaultAttempts
	}
	if r.Base <= 0 {
		r.Base = DefaultBase
	}
	if r.Ceiling <= 0 {
		r.Ceiling = DefaultCeiling
	}
	if r.Jitter == nil {
		r.Jitter = full
	}
	return r
}

func full(capped time.Duration) time.Duration {
	return rand.N(capped + 1) //nolint:gosec // backoff jitter needs no secure randomness
}

// Capped is the cap of the wait after the attempt: Base doubled for each attempt before it, at most Ceiling.
func (r Retry) Capped(attempt int) time.Duration {
	r = r.filled()
	wait := r.Base
	for range attempt - 1 {
		if wait >= r.Ceiling {
			break
		}
		wait *= 2
	}
	return min(wait, r.Ceiling)
}

// Wait is the jittered wait after the attempt.
func (r Retry) Wait(attempt int) time.Duration {
	return r.filled().Jitter(r.Capped(attempt))
}

// codeOf is the error code an answer names: its error type header, the __type or code of a JSON body, or the Code of
// an XML body.
func codeOf(header string, body []byte) string {
	if header != "" {
		code, _, _ := strings.Cut(header, ":")
		return code
	}
	var answer struct {
		Type string `json:"__type"`
		Code string `json:"code"`
	}
	if json.Unmarshal(body, &answer) == nil {
		found := answer.Type
		if found == "" {
			found = answer.Code
		}
		return found[strings.LastIndex(found, "#")+1:]
	}
	var xmlAnswer struct {
		Code      string `xml:"Code"`
		ErrorCode string `xml:"Error>Code"`
	}
	if xml.Unmarshal(body, &xmlAnswer) == nil {
		return xmlAnswer.Code + xmlAnswer.ErrorCode
	}
	return ""
}

// ErrSource refuses a credentials source the driver cannot read.
var ErrSource = errors.New("the credentials source is not one the AWS driver reads")

// Source gives the reader of the customer's credentials a source names: env reads the standard AWS keys from the
// environment, and env:<PREFIX> reads them under that prefix. It reads no value until a call is signed.
func Source(source string, env func(string) string) (func(string) string, error) {
	if env == nil {
		env = func(string) string { return "" }
	}
	if source == "env" {
		return env, nil
	}
	prefix, found := strings.CutPrefix(source, "env:")
	if !found || prefix == "" {
		return nil, fmt.Errorf("%w: %q is not env or env:<PREFIX>", ErrSource, source)
	}
	return func(key string) string { return env(prefix + key) }, nil
}
