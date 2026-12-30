package events

// The AG-UI event types the guard emits.
const (
	TypeRunStarted     = "RUN_STARTED"
	TypeRunFinished    = "RUN_FINISHED"
	TypeRunError       = "RUN_ERROR"
	TypeStepStarted    = "STEP_STARTED"
	TypeStepFinished   = "STEP_FINISHED"
	TypeToolCallStart  = "TOOL_CALL_START"
	TypeToolCallArgs   = "TOOL_CALL_ARGS"
	TypeToolCallEnd    = "TOOL_CALL_END"
	TypeToolCallResult = "TOOL_CALL_RESULT"
	TypeCustom         = "CUSTOM"
)

// The STEP_FINISHED statuses of the contract.
const (
	StatusDone    = "done"
	StatusFailed  = "failed"
	StatusSkipped = "skipped"
	StatusStopped = "stopped"
	StatusWaiting = "waiting"
	StatusUnknown = "unknown"
	StatusParked  = "parked"
)

// The RUN_FINISHED outcomes of the contract.
const (
	OutcomeCompleted = "completed"
	OutcomeStopped   = "stopped"
	OutcomeFailed    = "failed"
)

// The reasons a run parks for, the closed list of run.parked in the contract's events schema.
const (
	ParkBudget             = "budget"
	ParkUnknownWrite       = "unknown-write"
	ParkVersionUnavailable = "version-unavailable"
)

// The custom event names the guard emits.
const (
	NameApprovalRequested = "approval.requested"
	NameApprovalAnswered  = "approval.answered"
	NameApprovalSkipped   = "approval.skipped"
	NameApprovalBound     = "approval.bound"
	NameApprovalRefused   = "approval.refused"
	NameApprovalExpired   = "approval.expired"
	NameApprovalReminded  = "approval.reminded"
	NameApprovalEscalated = "approval.escalated"
	NameGateStopped       = "gate.stopped"
	NameCostUpdated       = "cost.updated"
	NameGuardBlocked      = "guard.blocked"
	NameNotifySent        = "notify.sent"
	NameAgentStarted      = "agent.started"
	NameAgentFinished     = "agent.finished"
	NameWaitStarted       = "wait.started"
	NameWaitEnded         = "wait.ended"
	NameFallbackUsed      = "fallback.used"
	NameWriteSent         = "write.sent"
	NameWriteReconciled   = "write.reconciled"
	NameRunParked         = "run.parked"
	NameModelAttempt      = "model.attempt"
	// NameModelMode is the waiting mode of an AI step that could park: callback as it parks, or live with why.
	NameModelMode = "model.mode"
	// NameLoopCheckpoint is a loop's checkpoint written: its step, how many items it has done, how many the batch
	// held and its status, never an item's content.
	NameLoopCheckpoint = "loop.checkpoint"
	// NameLoopRestarted is a loop over a paged read tool read again from the start because the far side refused its
	// bookmark, with the step and the tool, never the bookmark.
	NameLoopRestarted = "loop.restarted"
	// NameResearchRound is one round of a research step: its branches, how many answered, its named gaps and how the
	// round ended (B16).
	NameResearchRound = "research.round"
	// NameWorkNearCeiling is a step still running near the ceiling of its invocation or time profile, once per attempt,
	// with the time left; it never fails the run (B18).
	NameWorkNearCeiling = "work.near_ceiling"
	NameBudgetStopped   = "budget.stopped"
	NameBudgetRaised    = "budget.raised"
	// NameBudgetFinishAllowed is a person's word that the step a run parked on at its budget may finish, after which
	// the run ends.
	NameBudgetFinishAllowed = "budget.finish_allowed"
	// NameControlApplied is a control that reached a run: Stop stopped it, Emergency stop held it, or the operator
	// released or cancelled it, with who, the action, the reason and when.
	NameControlApplied = "control.applied"
	// NameEvalScored is one eval's score of a run, with its name and threshold. The guard names it and the receipt
	// shows it; no producer is built yet.
	NameEvalScored = "eval.scored"
	// NameModelText is a piece of a streamed answer, sent live over the event stream and never stored.
	NameModelText = "model.text"
	// NameConnectorCalled is one connector tool the guard ran, refused or tried without a usable answer, with no input
	// and no answer on it.
	NameConnectorCalled = "connector.called"
	// NameApprovalAnswerRefused is an answer from a channel the guard refused, with nothing recorded on the approval.
	NameApprovalAnswerRefused = "approval.answer_refused"
	// NameMemoryRecalled is a recall the guard ran: the memory, the subject's kind and digest and the fields, never the
	// subject id or a value.
	NameMemoryRecalled = "memory.recalled"
	// NameMemoryRemembered is a remember the guard ran, or would have run in a fakes, replay or test run.
	NameMemoryRemembered = "memory.remembered"
	// NameMemoryForgotten is a forget the guard ran.
	NameMemoryForgotten = "memory.forgotten"
	// NameKnowledgeSearched is a search the guard ran, with the passages used by id and version and never their text.
	NameKnowledgeSearched = "knowledge.searched"
	// NameKnowledgeSynced is a knowledge set read in from its sources, as counts.
	NameKnowledgeSynced = "knowledge.synced"
)

// The custom event names of Momo and the Brain, each carrying ids, codes, counts and times only.
const (
	NameLessonProposed      = "lesson.proposed"
	NameLessonAnswered      = "lesson.answered"
	NameLessonApplied       = "lesson.applied"
	NameLessonRewriteFailed = "lesson.rewrite_failed"
	NameLessonTicketed      = "lesson.ticketed"
	NameEntryUndone         = "entry.undone"
	NamePictureFiled        = "picture.filed"
	NameThingStuck          = "thing.stuck"
	NameHappeningUnhandled  = "happening.unhandled"
)

// The keys of a model.text value besides its step.
const (
	KeyAttemptID = "attemptId"
	KeySequence  = "sequence"
	KeyText      = "text"
)
