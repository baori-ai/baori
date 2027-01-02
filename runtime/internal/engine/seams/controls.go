package seams

// The columns of the B7 table a choke point asks about.
const (
	ColumnNewRuns     = "newRuns"
	ColumnRunningWork = "runningWork"
	ColumnParkedRuns  = "parkedRuns"
	ColumnSchedules   = "schedules"
	ColumnTickets     = "ticketsThatArrive"
)

// The outcomes a column can have. OutcomeAsToday is every column with no control in force.
const (
	OutcomeAsToday      = "asToday"
	OutcomeQueue        = "queue"
	OutcomeRefuse       = "refuse"
	OutcomeRefuseAtOnce = "refuseAtOnce"
	OutcomeFinish       = "finish"
	OutcomeStop         = "stop"
	OutcomeHold         = "hold"
	OutcomeWait         = "wait"
	OutcomeCancel       = "cancel"
	OutcomeSkip         = "skip"
	OutcomeOff          = "off"
	OutcomeKeep         = "keep"
)

// Verdict is what the control in force does to one column now: the outcome, the control and who applied it, the
// reason given, and the fixed sentence a refusal carries.
type Verdict struct {
	Outcome string
	Action  string
	// Name is the section 3 word of the action, such as Emergency stop.
	Name     string
	Who      string
	Reason   string
	Sentence string
	// HeldOnly leaves a run alone that is not held when its lock is taken; Release and Cancel set it.
	HeldOnly bool
}

// Controls is the seam every choke point reads the control state through. It reads the run database each time it is
// asked, so a control applied by one guard process is obeyed by every other at once. Nil answers as today.
type Controls interface {
	Verdict(column string) (Verdict, error)
}
