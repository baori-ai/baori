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

// Price is what a million tokens in and out cost, in the agent's budget currency.
type Price struct {
	In       float64 `json:"in"`
	Out      float64 `json:"out"`
	Currency string  `json:"currency"`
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
}

// Answer is how one call ended. Reason is one sentence with no provider body and no key.
type Answer struct {
	Outcome    string
	Output     any
	TokensIn   int
	TokensOut  int
	RequestID  string
	RetryAfter time.Duration
	Reason     string
}

// Caller makes one call to a model. A driver's adapter in the guard satisfies it.
type Caller interface {
	Call(ctx context.Context, req Request) Answer
}

// Cost is the money and tokens of a number of tokens in and out at the entry's price.
func (e Entry) Cost(tokensIn, tokensOut int) *events.Cost {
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

// MostCost is the most one request can cost: its most input tokens and its most output tokens at the entry's price.
// The ledger reserves it before the call, and a call cut off counts it as an estimate.
func (e Entry) MostCost(req Request) *events.Cost {
	return e.Cost(MostTokensIn(req), req.MaxTokens)
}
