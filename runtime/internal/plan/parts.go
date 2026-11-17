package plan

// Condition records what a condition reads and the sentence the view shows; the code runs in the worker.
type Condition struct {
	Reads []string `json:"reads"`
	Label string   `json:"label,omitempty"`
	Check *Check   `json:"check,omitempty"`
}

// Check is a condition as data: the guard reads it to judge a false for itself, and never runs the code. Value has no
// omitempty, so a null survives the round trip through the stored plan.
type Check struct {
	Read  string `json:"read"`
	Op    string `json:"op"`
	Value any    `json:"value"`
}

// The failure actions of the contract that the guard acts on by name.
const (
	ActionContinue = "continue"
	ActionAlert    = "alert"
	ActionHandOver = "handover"
)

// FailureAction says what happens when a step gives up, a gate fails or a wait runs out.
type FailureAction struct {
	Action string         `json:"action"`
	To     string         `json:"to,omitempty"`
	Via    map[string]any `json:"via,omitempty"`
	Reason string         `json:"reason,omitempty"`
}

// Retry is the retry policy of a step.
type Retry struct {
	Tries   int       `json:"tries,omitempty"`
	Backoff []float64 `json:"backoff,omitempty"`
	Timeout Duration  `json:"timeout,omitzero"`
}

// Idempotency is the provider's idempotency contract, declared by the connector.
type Idempotency struct {
	Supported bool     `json:"supported,omitempty"`
	Retention Duration `json:"retention,omitzero"`
	Scope     string   `json:"scope,omitempty"`
}

// Money is an amount in a currency.
type Money struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

// Envelope is one budget envelope.
type Envelope struct {
	Money  *Money   `json:"money,omitempty"`
	Tokens int      `json:"tokens,omitempty"`
	Steps  int      `json:"steps,omitempty"`
	Time   Duration `json:"time,omitzero"`
}

// Budget is the top envelope of an agent.
type Budget struct {
	Run   *Envelope `json:"run,omitempty"`
	Month *Envelope `json:"month,omitempty"`
	// Park makes a run at its run or month money or token budget wait for a person instead of failing.
	Park *Park `json:"park,omitempty"`
}

// Park is how a run parked at its budget waits: the highest limit a raise may reach, and how long it waits.
type Park struct {
	Most *Envelope `json:"most"`
	Wait Duration  `json:"wait"`
}
