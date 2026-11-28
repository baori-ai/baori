package wire

import "errors"

// ErrContextUnknown means the worker holds no context for the run and digest a call named, so it ran nothing: the
// guard sends the full context again (FR-18).
var ErrContextUnknown = errors.New("context-unknown")

// HeldContext names a context the worker holds for one run, by the digest of its JSON text. A call that names one
// carries in its context only what was set since that context was sent, and the worker lays it over the held one.
type HeldContext struct {
	Run    string `json:"run"`
	Digest string `json:"digest"`
}

// HoldRequest gives the worker a run's context once, for the calls that name its digest. Text is the context's JSON
// text, and the worker keeps it only when the hex SHA-256 of those bytes is the digest.
type HoldRequest struct {
	Run    string `json:"run"`
	Digest string `json:"digest"`
	Text   string `json:"text"`
}

// HoldResponse says the worker holds the context.
type HoldResponse struct {
	Held bool `json:"held"`
}

// DropRequest tells the worker a run's drive ended, so it drops every context it holds for that run.
type DropRequest struct {
	Run string `json:"run"`
}

// DropResponse is the worker's empty acknowledgement of a drop.
type DropResponse struct{}
