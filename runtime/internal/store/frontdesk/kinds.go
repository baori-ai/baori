package frontdesk

// Kind is what an item is. The list is closed: memory and knowledge are never on the desk.
type Kind string

const (
	// ApprovalCopy is a copy of an approval card, copied from the run database.
	ApprovalCopy Kind = "approval-copy"
	// StatusCard is a card of a run's status, copied from the run database after each status change.
	StatusCard Kind = "status-card"
	// TicketCheck says a resume ticket's answer is already kept in the run database.
	TicketCheck Kind = "ticket-check"
	// WebhookDedup holds one webhook delivery or idempotency key for its retry window.
	WebhookDedup Kind = "webhook-dedup"
	// WakeClaim holds one wake that a guard took, so a repeat of it is handled once.
	WakeClaim Kind = "wake-claim"
	// RateLimit is a fixed-window counter of one caller.
	RateLimit Kind = "rate-limit"
	// ShortAnswer is a short answer kept for a caller who waits.
	ShortAnswer Kind = "short-answer"
	// KindBrainQueue is the per-tenant counter of happenings queued for the Brain, which intake reads before it
	// opens the run database.
	KindBrainQueue Kind = "brain-queue"
)

// Kinds lists every kind the desk keeps.
func Kinds() []Kind {
	return []Kind{ApprovalCopy, StatusCard, TicketCheck, WebhookDedup, WakeClaim, RateLimit, ShortAnswer, KindBrainQueue}
}

// Known says whether the kind is on the list.
func (k Kind) Known() bool {
	for _, known := range Kinds() {
		if k == known {
			return true
		}
	}
	return false
}
