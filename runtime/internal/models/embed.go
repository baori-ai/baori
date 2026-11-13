package models

import (
	"context"
	"time"
)

// EmbedRequest asks one embedding model for a vector of each text, in order.
type EmbedRequest struct {
	Model string
	Texts []string
}

// Embedded is how one embedding call ended: a vector per text in the order asked, the input tokens, and on failure
// the outcome and one sentence with no provider body and no key.
type Embedded struct {
	Outcome    string
	Vectors    [][]float64
	TokensIn   int
	Estimate   bool
	RequestID  string
	RetryAfter time.Duration
	Reason     string
}

// Embedder makes one embedding call. A driver's adapter in the guard satisfies it; the worker never holds one.
type Embedder interface {
	Embed(ctx context.Context, req EmbedRequest) Embedded
}
