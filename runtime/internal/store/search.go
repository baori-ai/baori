package store

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
)

// PageSize is the most runs one search page holds.
const PageSize = 100

// MostCodes is the most error codes the codes list holds.
const MostCodes = 200

// ErrBadCursor marks a cursor that is not one a search gave.
var ErrBadCursor = errors.New("the cursor is not one a search gave")

// RunQuery is one run search: each filter optional, Agents the agents the caller may see (none means all), a cursor
// from the page before, and the page size, PageSize when zero.
type RunQuery struct {
	Agent  string
	Status string
	Code   string
	From   time.Time
	To     time.Time
	Agents []string
	Cursor string
	Limit  int
}

// RunCost is what a run's model calls cost, summed from its model.attempt events only. Unknown is true when a call
// reported no usage; Called is false for a run that called no model, whose cost is zero.
type RunCost struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency,omitempty"`
	Tokens   int     `json:"tokens"`
	Called   bool    `json:"called"`
	Unknown  bool    `json:"unknown,omitempty"`
}

// RunRow is one run as the run list shows it.
type RunRow struct {
	ID        string    `json:"id"`
	Agent     string    `json:"agent"`
	Status    string    `json:"state"`
	ErrorCode string    `json:"errorCode,omitempty"`
	Created   time.Time `json:"created"`
	Finished  time.Time `json:"finished,omitzero"`
	Cost      RunCost   `json:"cost"`
	Mode      string    `json:"mode,omitempty"`
	Entry     string    `json:"entry,omitempty"`
	// Actor is who started the run.
	Actor events.Actor `json:"actor,omitzero"`
	Order int64        `json:"-"`
}

// RunPage is one page of a search, the cursor of the next page empty on the last. Filling is true while runs stored
// before version 6 are still being filled in the background, so the search may not find them yet.
type RunPage struct {
	Runs    []RunRow `json:"runs"`
	Next    string   `json:"next,omitempty"`
	Filling bool     `json:"filling,omitempty"`
}

// CodeCount is one error code seen on runs, how many runs ended with it and its catalog description.
type CodeCount struct {
	Code        string `json:"code"`
	Runs        int    `json:"runs"`
	Description string `json:"description"`
}

// Size is the query's page size.
func (q RunQuery) Size() int {
	if q.Limit <= 0 || q.Limit > PageSize {
		return PageSize
	}
	return q.Limit
}

// Matches says whether a row passes the query's filters, the cursor aside. From and To are both included.
func (q RunQuery) Matches(row RunRow) bool {
	return q.fields(row) && (q.From.IsZero() || !row.Created.Before(q.From)) &&
		(q.To.IsZero() || !row.Created.After(q.To)) && (len(q.Agents) == 0 || slices.Contains(q.Agents, row.Agent))
}

func (q RunQuery) fields(row RunRow) bool {
	return (q.Agent == "" || row.Agent == q.Agent) && (q.Status == "" || row.Status == q.Status) &&
		(q.Code == "" || row.ErrorCode == q.Code)
}

// CursorOf is the opaque cursor after a row: its created time and its order.
func CursorOf(row RunRow) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(row.Created.UnixNano(), 10) + "." +
		strconv.FormatInt(row.Order, 10)))
}

// ReadCursor reads a cursor back as the created time in nanoseconds and the order it stands after.
func ReadCursor(cursor string) (int64, int64, error) {
	data, err := base64.RawURLEncoding.DecodeString(cursor)
	created, order, found := strings.Cut(string(data), ".")
	at, atErr := strconv.ParseInt(created, 10, 64)
	ord, ordErr := strconv.ParseInt(order, 10, 64)
	if err != nil || !found || atErr != nil || ordErr != nil {
		return 0, 0, ErrBadCursor
	}
	return at, ord, nil
}

// Summarise reads a run's row from the run and its stored events: its error code, when it finished and its cost.
func Summarise(run Run, stored []Event) RunRow {
	row := RunRow{
		ID: run.ID, Agent: run.Agent, Status: run.Status, Created: run.Created.UTC(), Mode: run.Mode,
		Entry: run.Entry, Actor: run.Actor,
	}
	seen := map[string]bool{}
	for _, event := range stored {
		if IsUsage(event) {
			key := UsageKey(event)
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		row.Read(event)
	}
	row.Finished = row.Finished.UTC()
	return row
}

// IsUsage says whether an event is a model call's usage, the one source of a run's cost.
func IsUsage(event Event) bool {
	return event.Type == events.TypeCustom && event.Name == events.NameModelAttempt
}

// UsageKey names one usage by all it says (its step, attempt, request and cost) and its time, read the same before and
// after storing, so a usage written twice, as after a restart, is counted once.
func UsageKey(event Event) string {
	data, _ := json.Marshal([]any{event.Value, event.Timestamp})
	var plain any
	_ = json.Unmarshal(data, &plain)
	key, _ := json.Marshal(plain)
	return string(key)
}

// Read folds one event into the row: a code is kept until the run completes, the end time and each model cost.
func (row *RunRow) Read(event Event) {
	switch {
	case event.Code != "":
		row.ErrorCode = event.Code
	case event.Type == events.TypeRunFinished && event.Outcome != events.OutcomeFailed:
		row.ErrorCode = ""
	}
	if event.Type == events.TypeRunFinished || event.Type == events.TypeRunError {
		row.Finished = event.Timestamp.Time
	}
	if IsUsage(event) {
		row.Cost.Add(event.Value)
	}
}

// Add counts one model.attempt's cost.
func (c *RunCost) Add(value map[string]any) {
	var cost events.Cost
	if data, err := json.Marshal(value["cost"]); err == nil {
		_ = json.Unmarshal(data, &cost)
	}
	c.Called = true
	c.Tokens += cost.TokensIn + cost.TokensOut + cost.CacheReadTokens + cost.CacheWriteTokens
	if estimate, _ := value["estimate"].(bool); estimate {
		c.Unknown = true
	}
	if cost.Money != nil {
		c.Amount += cost.Money.Amount
		c.Currency = cost.Money.Currency
	}
}

// SortCodes orders code counts most runs first, then by code, at most MostCodes of them.
func SortCodes(counts map[string]int) []CodeCount {
	codes := make([]CodeCount, 0, len(counts))
	for code, runs := range counts {
		codes = append(codes, CodeCount{Code: code, Runs: runs, Description: Describe(code)})
	}
	slices.SortFunc(codes, func(a, b CodeCount) int {
		if a.Runs != b.Runs {
			return b.Runs - a.Runs
		}
		return strings.Compare(a.Code, b.Code)
	})
	return codes[:min(len(codes), MostCodes)]
}

// PinnedLimit is how many releases one read of the pinned runs names at most.
const PinnedLimit = 100

// PinnedRelease is one release with runs that are not finished: how many, and when the oldest started.
type PinnedRelease struct {
	Digest string
	Runs   int
	Oldest time.Time
}

// PinnedRuns is what the runs that are not finished need: each release they started on, the release of the oldest run
// first, whether more were left out, and the runs that carry no release. It holds counts and times, never a run.
type PinnedRuns struct {
	Releases   []PinnedRelease
	More       bool
	Unrecorded PinnedRelease
}

// Unfinished lists the statuses of a run that still needs the release it started on.
func Unfinished() []string {
	return []string{RunRunning, RunWaiting, RunParked, RunQueued, RunHeld}
}

var releaseDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// IsReleaseDigest says whether a text is a release digest, sha256: and 64 hex digits.
func IsReleaseDigest(text string) bool { return releaseDigest.MatchString(text) }

// PinnedOf puts the counted releases in order, moves each that names no release digest under Unrecorded, and keeps at
// most PinnedLimit.
func PinnedOf(counted []PinnedRelease) PinnedRuns {
	found := PinnedRuns{Releases: []PinnedRelease{}}
	for _, one := range counted {
		if IsReleaseDigest(one.Digest) {
			found.Releases = append(found.Releases, one)
			continue
		}
		found.Unrecorded.add(one)
	}
	slices.SortFunc(found.Releases, func(a, b PinnedRelease) int {
		return cmp.Or(a.Oldest.Compare(b.Oldest), cmp.Compare(a.Digest, b.Digest))
	})
	if found.More = len(found.Releases) > PinnedLimit; found.More {
		found.Releases = found.Releases[:PinnedLimit]
	}
	return found
}

func (p *PinnedRelease) add(one PinnedRelease) {
	if p.Runs == 0 || one.Oldest.Before(p.Oldest) {
		p.Oldest = one.Oldest
	}
	p.Runs += one.Runs
}
