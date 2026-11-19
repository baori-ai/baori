package store

import "time"

// The scopes of a lease.
const (
	// LeaseRun is the lease of a run a guard process drives, keyed by the run id.
	LeaseRun = "run"
	// LeaseSync is the lease of a scheduled knowledge sync, keyed by its set.
	LeaseSync = "sync"
	// LeaseQueue is the lease of the pass that starts the runs queued for later, so they start in arrival order.
	LeaseQueue = "queue"
)

// Lease says which guard process holds a scope and key, and until when. A lease whose until has passed is free.
type Lease struct {
	Scope  string
	Key    string
	Holder string
	Until  time.Time
}

// TicketAnswer is an answer posted to a slow tool's ticket: the run, step path and attempt it answers, the posted
// value and when it came. It never holds the token or the ticket address.
type TicketAnswer struct {
	RunID   string
	Path    string
	Attempt int
	Payload any
	At      time.Time
	// Delivered marks an answer whose step attempt ended, so no pass gives it to its run again.
	Delivered bool
}

// Took names the held early answer a step took, by its path and attempt in the ticket answers, so saving the step's
// result marks that answer delivered in the same write.
type Took struct {
	Path    string `json:"path"`
	Attempt int    `json:"attempt"`
}

// Claims is what keeps two guard processes apart on one store: leases, and the first answer of a ticket.
type Claims interface {
	// TakeLease takes a lease when it is free, lapsed by now, or already this holder's, which renews it, in one
	// atomic step. It gives the lease that holds the key and whether this call took it.
	TakeLease(lease Lease, now time.Time) (Lease, bool, error)
	// FreeLease lets a lease go, only while the holder given still holds it. It says whether a lease was freed.
	FreeLease(scope, key, holder string) (bool, error)
	// HeldLease reads the live lease of a scope and key; a lapsed lease is not held.
	HeldLease(scope, key string, now time.Time) (Lease, bool, error)
	// SaveTicketAnswer keeps the first answer of a run, path and attempt. It gives the answer kept and whether this
	// call saved it; a later answer leaves the first as it was.
	SaveTicketAnswer(answer TicketAnswer) (TicketAnswer, bool, error)
	// TicketAnswers lists the ticket answers of a run, oldest first.
	TicketAnswers(runID string) ([]TicketAnswer, error)
	// LapsedRuns lists a page of the runs of a status whose run lease lapsed by now or that hold none, in the order
	// they were created, after the position given, at most limit. It gives the position of the last run listed. Saving
	// a step result that is not waiting marks the ticket answer of that step attempt delivered, in the same write.
	LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error)
	// UndeliveredAnswers lists a page of the ticket answers not yet delivered to waiting runs, ordered by run, path and
	// attempt, after the answer given, at most limit.
	UndeliveredAnswers(after TicketAnswer, limit int) ([]TicketAnswer, error)
	// HoldAnswer keeps an early answer under its run and path, at the attempt after the last one held there. The same
	// payload held there already is a repeat: nothing is written and it is not counted. When most answers not yet
	// delivered are held there, it refuses with ErrHeldFull. It says whether this call held the answer.
	HoldAnswer(answer TicketAnswer, most int) (bool, error)
	// ForgetHeld deletes at most limit held answers whose path starts with the prefix, of runs that ended or are gone,
	// oldest received first, and says how many it deleted.
	ForgetHeld(prefix string, limit int) (int, error)
}

// LeaseFree tells whether a lease may be taken by a holder at a time: nobody holds it, it lapsed, or it is theirs.
func LeaseFree(held Lease, found bool, holder string, now time.Time) bool {
	return !found || held.Holder == holder || !now.Before(held.Until)
}
