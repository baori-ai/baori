// Package models holds the project's models, read from .baori/models.json: each model name agent.yaml uses, its pinned
// provider models in fallback order with their connection and price, and the prompt text of each AI step. It also
// holds the seam a model driver answers through and the cost of one call. The file never holds a key.
package models

import (
	"context"
	"encoding/json"
	"math"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Format is the models format version this guard reads.
const Format = 1

// perMillion is how many tokens a price is stated for.
const perMillion = 1e6

// ToolOverhead bounds the input tokens a forced tool call adds beyond the request's own text: the provider's tool-use
// system prompt (a few hundred tokens at Anthropic), the tool's name and description, and the fixed text the adapter
// wraps the input and a retry's quote in.
const ToolOverhead = 1024

// Price is what a million tokens in and out cost, in the agent's budget currency, and a million input tokens written
// to or read from the prompt cache. A cache rate left out costs the in price.
type Price struct {
	In         float64  `json:"in"`
	Out        float64  `json:"out"`
	CacheWrite *float64 `json:"cacheWrite,omitempty"`
	CacheRead  *float64 `json:"cacheRead,omitempty"`
	Currency   string   `json:"currency"`
}

func orIn(rate *float64, in float64) float64 {
	if rate == nil {
		return in
	}
	return *rate
}

// Entry is one pinned provider model.
type Entry struct {
	Driver     string `json:"driver"`
	Connection string `json:"connection"`
	Model      string `json:"model"`
	MaxTokens  int    `json:"maxTokens"`
	Price      Price  `json:"price"`
}

// ID names the model as driver:model.
func (e Entry) ID() string {
	return e.Driver + ":" + e.Model
}

// Table is every model name of the project and the prompt texts.
type Table struct {
	Format  int                `json:"format"`
	Models  map[string][]Entry `json:"models"`
	Prompts map[string]string  `json:"prompts"`
	// Embeddings are the embedding models knowledge sets are pinned to, by driver:model.
	Embeddings map[string]Embedding `json:"embeddings,omitempty"`
}

// Embedding is one pinned embedding model: where it is called, the size of its vectors and its input price.
type Embedding struct {
	Driver     string `json:"driver"`
	Connection string `json:"connection"`
	Model      string `json:"model"`
	Dimensions int    `json:"dimensions"`
	Price      Price  `json:"price"`
}

// Cost is what embedding the given input tokens costs at the pinned price.
func (e Embedding) Cost(tokensIn int) *events.Cost {
	return Entry{Price: e.Price}.Cost(tokensIn, 0)
}

// Entries gives the models of a name in fallback order, none for an unknown name.
func (t *Table) Entries(name string) []Entry {
	if t == nil {
		return nil
	}
	return t.Models[name]
}

// Prompt gives the prompt text of an AI step, empty when it names none.
func (t *Table) Prompt(step string) string {
	if t == nil {
		return ""
	}
	return t.Prompts[step]
}

// The ways one call can end.
const (
	OutcomeAnswered  = "answered"
	OutcomeInvalid   = "invalid"
	OutcomeTransient = "transient"
	OutcomeTimeout   = "timeout"
	OutcomeRefused   = "refused"
)

// Request is one call to a model: the pinned id, the prompt, the step's input, the schema the answer must meet, the
// most output tokens, and the schema error of the answer before it when this call is the retry.
type Request struct {
	Model     string
	Prompt    string
	Input     any
	Schema    json.RawMessage
	MaxTokens int
	Quote     string
	// OnText, when set, asks the driver to stream and is given each piece of the answer's text as it arrives. It is
	// never given a key, a header or a provider body.
	OnText func(text string)
}

// Answer is how one call ended. TokensIn are the plain input tokens, without those written to or read from the
// prompt cache. Reason is one sentence with no provider body and no key.
type Answer struct {
	Outcome    string
	Output     any
	TokensIn   int
	TokensOut  int
	CacheWrite int
	CacheRead  int
	// Estimate marks token counts the server did not report, counted at their most.
	Estimate   bool
	RequestID  string
	RetryAfter time.Duration
	Reason     string
}

// Caller makes one call to a model. A driver's adapter in the guard satisfies it.
type Caller interface {
	Call(ctx context.Context, req Request) Answer
}

// free says the entry costs nothing, as a local model: its costs carry tokens and no money.
func (e Entry) free() bool {
	return e.Price.In == 0 && e.Price.Out == 0 && orIn(e.Price.CacheWrite, 0) == 0 && orIn(e.Price.CacheRead, 0) == 0
}

// Cost is the money and tokens of a number of tokens in and out at the entry's price. A free entry's cost holds the
// tokens only, so it fits a budget in any currency.
func (e Entry) Cost(tokensIn, tokensOut int) *events.Cost {
	if e.free() {
		return &events.Cost{TokensIn: tokensIn, TokensOut: tokensOut}
	}
	amount := (float64(tokensIn)*e.Price.In + float64(tokensOut)*e.Price.Out) / perMillion
	rounded := math.Round(amount*1e9) / 1e9
	return &events.Cost{
		Money:    &plan.Money{Amount: rounded, Currency: e.Price.Currency},
		TokensIn: tokensIn, TokensOut: tokensOut,
	}
}

// MostTokensIn is the most input tokens a request can take: no token is shorter than one byte, so the bytes of the
// prompt, the input, the schema and the quote bound the request's own text, and ToolOverhead bounds what the forced
// tool call adds to it.
func MostTokensIn(req Request) int {
	input, err := json.Marshal(req.Input)
	if err != nil {
		input = nil
	}
	return ToolOverhead + len(req.Prompt) + len(input) + len(req.Schema) + len(req.Quote)
}

// Priced is the cost of an answer's usage: plain input, cache writes and cache reads each at their own rate, and the
// output. The cached flag is set when any cache read was billed.
func (e Entry) Priced(answer Answer) *events.Cost {
	cost := e.Cost(answer.TokensIn, answer.TokensOut)
	cached := float64(answer.CacheWrite)*orIn(e.Price.CacheWrite, e.Price.In) +
		float64(answer.CacheRead)*orIn(e.Price.CacheRead, e.Price.In)
	if cost.Money != nil {
		cost.Money.Amount = math.Round((cost.Money.Amount+cached/perMillion)*1e9) / 1e9
	}
	cost.CacheWriteTokens, cost.CacheReadTokens, cost.Cached = answer.CacheWrite, answer.CacheRead, answer.CacheRead > 0
	return cost
}

// MostCost is the most one request can cost: its most input tokens at the entry's highest input rate, the cache-write
// rate when it is above the in price, and its most output tokens. The ledger reserves it before the call, so a cache
// write never costs more than was reserved, and a call cut off counts it as an estimate.
func (e Entry) MostCost(req Request) *events.Cost {
	highest := e
	highest.Price.In = max(e.Price.In, orIn(e.Price.CacheWrite, e.Price.In))
	return highest.Cost(MostTokensIn(req), req.MaxTokens)
}

// OutcomePending marks a background call the provider has not finished yet.
const OutcomePending = "pending"

// Background is what a driver with a provider background mode does beside Caller: start a call that answers later,
// fetch it by its id, and cancel it. A driver without it is live only. Fetch gives the call's metadata as it was
// started, and an answer that is pending until the call finished.
type Background interface {
	Start(ctx context.Context, req Request, metadata map[string]string) (string, Answer)
	Fetch(ctx context.Context, id string) (Answer, map[string]string)
	Cancel(ctx context.Context, id string) error
}

// Backgrounder is a caller that wraps another, such as one whose key is read on each call, and gives the background
// mode of the caller it wraps now.
type Backgrounder interface {
	Background() (Background, bool)
}

// BackgroundOf gives a caller's background mode, and false when its driver has none.
func BackgroundOf(caller Caller) (Background, bool) {
	if wrapped, ok := caller.(Backgrounder); ok {
		return wrapped.Background()
	}
	background, ok := caller.(Background)
	return background, ok
}
