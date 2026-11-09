package plan

import "encoding/json"

// The step kinds of the contract.
const (
	KindTool     = "tool"
	KindAI       = "ai"
	KindCode     = "code"
	KindGate     = "gate"
	KindApproval = "approval"
	KindNotify   = "notify"
	KindWait     = "wait"
	KindWaitFor  = "waitFor"
	KindAgent    = "agent"
	KindParallel = "parallel"
	KindSequence = "sequence"
	KindEach     = "each"
)

// AccessWrite marks a tool step that performs a write.
const AccessWrite = "write"

// Step holds the fields of every step kind in one flat struct; Kind says which apply.
type Step struct {
	ID           string          `json:"id"`
	Kind         string          `json:"kind"`
	Title        string          `json:"title,omitempty"`
	Reads        []string        `json:"reads,omitempty"`
	ReadsPartial bool            `json:"readsPartial,omitempty"`
	Condition    *Condition      `json:"condition,omitempty"`
	Optional     bool            `json:"optional,omitempty"`
	After        Duration        `json:"after,omitzero"`
	OrUse        *Step           `json:"orUse,omitempty"`
	Otherwise    *FailureAction  `json:"otherwise,omitempty"`
	Budget       *Envelope       `json:"budget,omitempty"`
	Retry        *Retry          `json:"retry,omitempty"`
	Timeout      Duration        `json:"timeout,omitzero"`
	Risk         string          `json:"risk,omitempty"`
	Untrusted    bool            `json:"untrusted,omitempty"`
	Tags         []string        `json:"tags,omitempty"`
	Metadata     json.RawMessage `json:"metadata,omitempty"`

	Tool        string       `json:"tool,omitempty"`
	Service     string       `json:"service,omitempty"`
	Access      string       `json:"access,omitempty"`
	Connection  string       `json:"connection,omitempty"`
	Hosts       []string     `json:"hosts,omitempty"`
	Secrets     []string     `json:"secrets,omitempty"`
	Connect     *Retry       `json:"connect,omitempty"`
	Unique      []string     `json:"unique,omitempty"`
	Idempotency *Idempotency `json:"idempotency,omitempty"`
	Reconcile   bool         `json:"reconcile,omitempty"`

	Step   string          `json:"step,omitempty"`
	Model  string          `json:"model,omitempty"`
	Prompt string          `json:"prompt,omitempty"`
	Skill  string          `json:"skill,omitempty"`
	Input  json.RawMessage `json:"input,omitempty"`
	Output json.RawMessage `json:"output,omitempty"`
	Unwrap string          `json:"unwrap,omitempty"`

	Approval      string         `json:"approval,omitempty"`
	Approvers     []string       `json:"approvers,omitempty"`
	Count         int            `json:"count,omitempty"`
	Via           map[string]any `json:"via,omitempty"`
	Shows         []string       `json:"shows,omitempty"`
	CanChange     []string       `json:"canChange,omitempty"`
	RemindAfter   Duration       `json:"remindAfter,omitzero"`
	EscalateAfter Duration       `json:"escalateAfter,omitzero"`
	EscalateTo    []string       `json:"escalateTo,omitempty"`
	Within        Duration       `json:"within,omitzero"`
	Binds         string         `json:"binds,omitempty"`

	Notification string   `json:"notification,omitempty"`
	Text         string   `json:"text,omitempty"`
	DataClasses  []string `json:"dataClasses,omitempty"`

	For   Duration `json:"for,omitzero"`
	Until string   `json:"until,omitempty"`

	Event   string          `json:"event,omitempty"`
	Source  string          `json:"source,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`

	Agent string `json:"agent,omitempty"`
	Plan  *Plan  `json:"plan,omitempty"`

	Steps       []Step `json:"steps,omitempty"`
	Concurrency int    `json:"concurrency,omitempty"`
}
