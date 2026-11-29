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
	// KindReduce is a loop that goes through a list in order, carrying something along, in one lane.
	KindReduce = "reduce"
	// KindResearch is research in rounds: a split, a branch run once per small question in lanes, and a join that
	// answers or asks another round (B16).
	KindResearch = "research"
	// KindMemory is a flow line that recalls, remembers or forgets; the guard applies every memory rule.
	KindMemory = "memory"
	// KindKnowledge is a flow line that searches a knowledge set; the guard shapes and marks what comes back.
	KindKnowledge = "knowledge"
)

// The verbs of a memory step and of a knowledge step.
const (
	VerbRecall   = "recall"
	VerbRemember = "remember"
	VerbForget   = "forget"
	VerbSearch   = "search"
)

// Known says whether a step kind is one of the contract's; Decode refuses any other.
func Known(kind string) bool {
	switch kind {
	case KindTool, KindAI, KindCode, KindGate, KindApproval, KindNotify, KindWait, KindWaitFor, KindAgent,
		KindParallel, KindSequence, KindEach, KindReduce, KindResearch, KindMemory, KindKnowledge:
		return true
	}
	return false
}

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
	Slow        bool         `json:"slow,omitempty"`
	Deadline    Duration     `json:"deadline,omitzero"`
	// CheckBack is how often a slow tool's check asks the outside job whether it finished, while its ticket is open.
	CheckBack Duration `json:"checkBack,omitzero"`

	Step   string `json:"step,omitempty"`
	Model  string `json:"model,omitempty"`
	Prompt string `json:"prompt,omitempty"`
	Skill  string `json:"skill,omitempty"`
	// Mode is how an AI step waits for its answer, live, callback or batch; empty lets the guard pick.
	Mode   string          `json:"mode,omitempty"`
	Input  json.RawMessage `json:"input,omitempty"`
	Output json.RawMessage `json:"output,omitempty"`
	Unwrap string          `json:"unwrap,omitempty"`

	Approval  string         `json:"approval,omitempty"`
	Approvers []string       `json:"approvers,omitempty"`
	Count     int            `json:"count,omitempty"`
	Via       map[string]any `json:"via,omitempty"`
	Shows     []string       `json:"shows,omitempty"`
	CanChange []string       `json:"canChange,omitempty"`
	// ChangeKinds marks a changeable field text, start or end, by its canChange name; an unmarked field keeps the
	// strict change rules.
	ChangeKinds map[string]string `json:"changeKinds,omitempty"`
	RemindAfter Duration          `json:"remindAfter,omitzero"`
	// RemindAgainAfter is when the second reminder comes due, set only beside RemindAfter.
	RemindAgainAfter Duration `json:"remindAgainAfter,omitzero"`
	EscalateAfter    Duration `json:"escalateAfter,omitzero"`
	EscalateTo       []string `json:"escalateTo,omitempty"`
	Within           Duration `json:"within,omitzero"`
	Binds            string   `json:"binds,omitempty"`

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
	// ItemKey names the item field that keys a loop's items; empty keys an item by its position in its source.
	ItemKey string `json:"itemKey,omitempty"`
	// Start is a reduce's carried value before the first item.
	Start json.RawMessage `json:"start,omitempty"`
	// Rounds, Branches and BranchWithin are a research step's caps: its most rounds, its most branches over every
	// round, and the deadline of each branch.
	Rounds       int      `json:"rounds,omitempty"`
	Branches     int      `json:"branches,omitempty"`
	BranchWithin Duration `json:"branchWithin,omitzero"`

	Memory      string          `json:"memory,omitempty"`
	Verb        string          `json:"verb,omitempty"`
	SubjectKind string          `json:"subjectKind,omitempty"`
	AboutReads  []string        `json:"aboutReads,omitempty"`
	Fields      []string        `json:"fields,omitempty"`
	Increment   []string        `json:"increment,omitempty"`
	Append      []string        `json:"append,omitempty"`
	Shape       json.RawMessage `json:"shape,omitempty"`
	KeepDays    int             `json:"keepDays,omitempty"`
	MaxKb       int             `json:"maxKb,omitempty"`
	Purpose     string          `json:"purpose,omitempty"`

	Set          string            `json:"set,omitempty"`
	ForReads     []string          `json:"forReads,omitempty"`
	DataClass    string            `json:"dataClass,omitempty"`
	Sources      []KnowledgeSource `json:"sources,omitempty"`
	Embedding    string            `json:"embedding,omitempty"`
	ModelShaping bool              `json:"modelShaping,omitempty"`
	// ShapingModels is the model list of config/models.ts that shapes a result when ModelShaping is on.
	ShapingModels string `json:"shapingModels,omitempty"`
	// PersonalEmbedding lets a personal set use its embedding model after the sync report and the go-ahead.
	PersonalEmbedding bool `json:"personalEmbedding,omitempty"`
	// Search is source when a question asks each connection source's own search; empty, the knowledge index.
	Search string `json:"search,omitempty"`
}

// KnowledgeSource is one source of a knowledge set: a folder in the app, or a place inside a connection.
type KnowledgeSource struct {
	Kind       string `json:"kind"`
	Location   string `json:"location"`
	Connection string `json:"connection,omitempty"`
	DataClass  string `json:"dataClass,omitempty"`
}

// The kinds of a knowledge source.
const (
	SourceFolder     = "folder"
	SourceConnection = "connection"
)

// SearchSource is the search of a set asked at its sources, not the knowledge index.
const (
	SearchSource = "source"
)
