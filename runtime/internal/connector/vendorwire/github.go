package vendorwire

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// GitHubFloor is the least a GitHub rate limit that states neither a retry-after nor a reset is waited, as GitHub asks.
const GitHubFloor = time.Minute

// GitHubWait says whether a 403 or 429 answer is GitHub's rate limit, known by its X-GitHub-Request-Id, and how long to
// wait before another attempt: retry-after seconds, else until x-ratelimit-reset when x-ratelimit-remaining is 0, else
// at least a minute. A 403 that states no limit and whose message names none is a refusal, not a limit.
func GitHubWait(status int, header http.Header, data []byte, now time.Time) (time.Duration, bool) {
	if header.Get("X-GitHub-Request-Id") == "" ||
		status != http.StatusForbidden && status != http.StatusTooManyRequests {
		return 0, false
	}
	if seconds, err := strconv.Atoi(strings.TrimSpace(header.Get("Retry-After"))); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second, true
	}
	reset, err := strconv.ParseInt(strings.TrimSpace(header.Get("X-RateLimit-Reset")), 10, 64)
	if strings.TrimSpace(header.Get("X-RateLimit-Remaining")) == "0" && err == nil {
		return max(time.Unix(reset, 0).Sub(now), 0), true
	}
	if status == http.StatusTooManyRequests || namesLimit(data) {
		return GitHubFloor, true
	}
	return 0, false
}

func namesLimit(data []byte) bool {
	var answer struct {
		Message string `json:"message"`
	}
	return json.Unmarshal(data, &answer) == nil && strings.Contains(strings.ToLower(answer.Message), "rate limit")
}

// ErrNotListed marks a call naming a value outside its connection's allow list. Nothing was sent.
var ErrNotListed = errors.New("it names a value its connection does not list, so nothing was sent")

// Allowed checks a call's input against its connection's allow list before any request: the named fields, joined by
// the separator, must be one listed value, compared without case as GitHub names are. A tool with no list passes.
func Allowed(allowed *connections.Allowed, input map[string]any) error {
	if allowed == nil {
		return nil
	}
	parts := make([]string, 0, len(allowed.Fields))
	for _, field := range allowed.Fields {
		parts = append(parts, fmt.Sprint(input[field]))
	}
	named := strings.Join(parts, allowed.Separator)
	for _, one := range allowed.Values {
		if strings.EqualFold(named, one) {
			return nil
		}
	}
	return fmt.Errorf("%w: %s. Add it to the connection's list in config/connections.ts, then build again",
		ErrNotListed, named)
}
