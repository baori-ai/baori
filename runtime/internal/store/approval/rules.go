// Package approval holds the rules an answer, an expiry and a nudge follow, the same on every store driver: the store
// keeps the record and calls these to change it, so the memory, embedded and Postgres stores agree.
package approval

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// firstRevision is not zero, so an answer that names no revision can never match one.
const firstRevision = 1

// Opened gives a new approval as the store keeps it: at its first revision.
func Opened(approval store.Approval) store.Approval {
	saved := store.CloneApproval(approval)
	saved.Revision = firstRevision
	return saved
}

// Take applies one answer to an approval with a compare-and-set per approver slot: the first answer in a slot wins,
// and the same person counts once. The answer must name the revision of the values its giver saw. A change voids the
// earlier approvals, which reopens their slots. The status leaves pending for exactly one answer: the one that
// completes the approval, by reaching the count or by declining.
func Take(approval *store.Approval, a store.Answer) error {
	if late := lateAnswer(approval, a); late != nil {
		return late
	}
	answer, err := admit(approval, a)
	if err != nil {
		return fmt.Errorf("approval %s: %w", approval.ID, err)
	}
	approval.Reopened = invalidatedSlots(approval, answer)
	if len(approval.Reopened) > 0 {
		approval.Answers = nil
	}
	approval.Answers = append(approval.Answers, answer)
	agree(approval, answer)
	approval.Status = statusAfter(approval, answer)
	return nil
}

// Expire moves a pending approval to expired when its deadline has come by the given time, and tells whether it did.
// An approval with no deadline never expires.
func Expire(approval *store.Approval, at time.Time) bool {
	due := !approval.ExpiresAt.IsZero() && !at.Before(approval.ExpiresAt)
	if approval.Status != store.ApprovalPending || !due {
		return false
	}
	approval.Status = store.ApprovalExpired
	return true
}

// Close moves a pending approval to expired whatever its deadline, as when a control ends its run, and tells whether
// it did. An approval already answered or expired stays as it is.
func Close(approval *store.Approval) bool {
	if approval.Status != store.ApprovalPending {
		return false
	}
	approval.Status = store.ApprovalExpired
	return true
}

// Nudge marks the reminder, the second reminder and the escalation of a pending approval that are due by the given
// time, each once, and lists the ones it marked: two reminders due at once are one remind nudge.
func Nudge(approval *store.Approval, at time.Time) []string {
	marked := []string{}
	if approval.Status != store.ApprovalPending {
		return marked
	}
	if due(approval.RemindAt, approval.Reminded, at) {
		approval.Reminded = true
		marked = append(marked, store.NudgeRemind)
	}
	if due(approval.RemindAgainAt, approval.RemindedAgain, at) {
		approval.RemindedAgain = true
		if len(marked) == 0 {
			marked = append(marked, store.NudgeRemind)
		}
	}
	if due(approval.EscalateAt, approval.Escalated, at) {
		approval.Escalated = true
		marked = append(marked, store.NudgeEscalate)
	}
	return marked
}

// Shift moves the deadline, reminders and escalation of a pending approval on by a duration; a time not set stays not
// set.
func Shift(approval *store.Approval, by time.Duration) {
	if approval.Status != store.ApprovalPending {
		return
	}
	for _, when := range []*time.Time{
		&approval.ExpiresAt, &approval.RemindAt, &approval.RemindAgainAt, &approval.EscalateAt,
	} {
		if !when.IsZero() {
			*when = when.Add(by)
		}
	}
}

func due(when time.Time, sent bool, at time.Time) bool {
	return !when.IsZero() && !sent && !at.Before(when)
}

// lateAnswer refuses an answer the deadline has passed by, ahead of the revision, change and slot checks, so a stale
// revision or a raised amount is told the same thing. An approval already answered stays that.
func lateAnswer(approval *store.Approval, a store.Answer) *store.LateAnswer {
	if approval.Status == store.ApprovalApproved || approval.Status == store.ApprovalDeclined {
		return nil
	}
	late := !approval.ExpiresAt.IsZero() && (a.At.IsZero() || !a.At.Before(approval.ExpiresAt))
	if approval.Status != store.ApprovalExpired && !late {
		return nil
	}
	return &store.LateAnswer{ID: approval.ID, ExpiresAt: approval.ExpiresAt}
}

func admit(approval *store.Approval, a store.Answer) (store.Answer, error) {
	if approval.Status != store.ApprovalPending {
		return a, store.ErrAlreadyAnswered
	}
	if a.Revision != approval.Revision {
		return a, fmt.Errorf("%w: this answer is for revision %d and the values are at %d",
			store.ErrStaleRevision, a.Revision, approval.Revision)
	}
	if err := checkChange(approval, a.Change); err != nil {
		return a, err
	}
	answer := a
	if answer.Slot == "" {
		answer.Slot = openSlot(approval)
	}
	if answer.Slot != "" && !slices.Contains(approval.Approvers, answer.Slot) {
		return a, fmt.Errorf("%w: %s", store.ErrNoSuchSlot, answer.Slot)
	}
	taken := slices.ContainsFunc(approval.Answers, func(earlier store.Answer) bool {
		return earlier.Slot == answer.Slot || earlier.By == answer.By
	})
	if answer.Slot == "" || taken {
		return a, store.ErrAlreadyAnswered
	}
	return answer, nil
}

// checkChange admits a change only to a field named in canChange, by its whole name. A dotted name must reach a value
// in what was proposed, because the approved input never grows a branch. A field the plan marks is held to its mark,
// and a change touching the start or end must leave the end after the start.
func checkChange(approval *store.Approval, change map[string]any) error {
	if err := checkOverlap(approval, change); err != nil {
		return err
	}
	for name, value := range change {
		if !slices.Contains(approval.CanChange, name) {
			return fmt.Errorf("%w: %s", store.ErrNotChangeable, name)
		}
		if strings.Contains(name, ".") && !reaches(approval, name) {
			return fmt.Errorf("%w: %s is not in what was proposed", store.ErrNotChangeable, name)
		}
		if err := checkLimit(approval, name, value); err != nil {
			return err
		}
	}
	return checkOrder(approval, change)
}

// checkOverlap refuses a change that names a field and a field inside it, such as message and message.subject, by
// itself or with a change agreed before: the two would set the same value twice, so neither can be applied as asked.
func checkOverlap(approval *store.Approval, change map[string]any) error {
	names := slices.AppendSeq(slices.Collect(maps.Keys(change)), maps.Keys(approval.Agreed))
	if parent, child, found := bind.Overlap(names); found {
		return fmt.Errorf("%w: %s and %s cannot both be changed, because %s is inside %s",
			store.ErrNotChangeable, parent, child, child, parent)
	}
	return nil
}

// checkLimit holds a change to what was proposed: a number stays between zero and it, so a change never grows the write
// in either direction, and a number held as text is treated the same. Text, a boolean or null over a value that is not
// a number has no order to break, so it passes. Anything else cannot be shown to stay in range: a number or digits with
// nothing to compare them to, digits over a list or object, which could hold a number those digits raise, or a list or
// object as the change, which could hold a higher number inside it.
func checkLimit(approval *store.Approval, name string, value any) error {
	if kind, marked := markedKind(approval, name); marked {
		return checkKind(name, kind, value, proposedValue(approval, name))
	}
	baseline := proposedValue(approval, name)
	if limit, isNumber := number(baseline); isNumber {
		got, gotNumber := number(value)
		return checkRange(name, limit, gotNumber && inRange(got, limit), value)
	}
	if text, isText := baseline.(string); isText && hasDigit(text) {
		return checkTextRange(name, text, value)
	}
	if isPlainValue(value) && (!holdsDigits(value) || (baseline != nil && isPlainValue(baseline))) {
		return nil
	}
	return fmt.Errorf("%w: %s has no number to compare %s to", store.ErrRaised, name, asJSON(value))
}

func checkRange(name string, limit float64, inside bool, value any) error {
	if inside {
		return nil
	}
	return fmt.Errorf("%w: %s is %s and a change must lie between zero and that, not %s",
		store.ErrRaised, name, asJSON(limit), asJSON(value))
}

// checkTextRange holds text to the limit in the text it replaces. When either will not parse, the change cannot be
// shown to stay in range, so it is refused: "1,200.00" must not pass for a lowering of "140.00".
func checkTextRange(name, baseline string, value any) error {
	limit, limitParsed := decimal(baseline)
	text, isText := value.(string)
	if !limitParsed || !isText {
		return fmt.Errorf("%w: %s is %q and %s cannot be compared to it", store.ErrRaised, name, baseline,
			asJSON(value))
	}
	got, gotParsed := decimal(text)
	return checkRange(name, limit, gotParsed && inRange(got, limit), value)
}

func hasDigit(text string) bool {
	return strings.ContainsFunc(text, unicode.IsDigit)
}

func holdsDigits(value any) bool {
	text, isText := value.(string)
	return isText && hasDigit(text)
}

// decimal reads text as a plain decimal number. It takes no exponent, hex, infinity or spaces, which the worker on the
// other side may read differently from how ParseFloat does.
func decimal(text string) (float64, bool) {
	plain := func(r rune) bool { return (r < '0' || r > '9') && r != '.' && r != '-' && r != '+' }
	if strings.ContainsFunc(text, plain) {
		return 0, false
	}
	got, err := strconv.ParseFloat(text, 64)
	return got, err == nil
}

func inRange(got, limit float64) bool {
	return got >= min(0, limit) && got <= max(0, limit)
}

func proposedValue(approval *store.Approval, name string) any {
	value, _ := lookup(approval, name)
	return value
}

// reaches says a dotted change name reaches a value: in the bound input when there is one, so a change never lands
// beside it, and in what is shown otherwise.
func reaches(approval *store.Approval, name string) bool {
	within := approval.Proposed
	if within == nil {
		within = approval.Shows
	}
	_, found := bind.At(within, name)
	return found
}

// lookup reads a change name in what was proposed, then in what is shown, by its literal key or its dotted path.
func lookup(approval *store.Approval, name string) (any, bool) {
	if value, ok := bind.At(approval.Proposed, name); ok {
		return value, true
	}
	return bind.At(approval.Shows, name)
}

func number(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	default:
		return 0, false
	}
}

func isPlainValue(value any) bool {
	switch value.(type) {
	case nil, string, bool:
		return true
	default:
		return false
	}
}

func openSlot(approval *store.Approval) string {
	for _, slot := range approval.Approvers {
		taken := slices.ContainsFunc(approval.Answers, func(a store.Answer) bool { return a.Slot == slot })
		if !taken {
			return slot
		}
	}
	return ""
}

// invalidatedSlots gives the slots an answer reopens: a change to what the earlier approvers saw voids their approvals,
// because they did not approve the new values.
func invalidatedSlots(approval *store.Approval, answer store.Answer) []string {
	if answer.Decision != store.ApprovalApproved || !changesValue(approval, answer.Change) {
		return nil
	}
	slots := make([]string, 0, len(approval.Answers))
	for _, earlier := range approval.Answers {
		slots = append(slots, earlier.Slot)
	}
	return slots
}

func changesValue(approval *store.Approval, change map[string]any) bool {
	for name, value := range change {
		if !sameValue(currentValue(approval, name), value) {
			return true
		}
	}
	return false
}

func currentValue(approval *store.Approval, name string) any {
	if value, ok := approval.Agreed[name]; ok {
		return value
	}
	return proposedValue(approval, name)
}

// agree keeps an approved change on the approval, where it outlives the answers a later change voids. A change to what
// is there moves the revision on, so an answer given before it can no longer count.
func agree(approval *store.Approval, answer store.Answer) {
	if answer.Decision != store.ApprovalApproved || len(answer.Change) == 0 {
		return
	}
	if changesValue(approval, answer.Change) {
		approval.Revision++
	}
	if approval.Agreed == nil {
		approval.Agreed = map[string]any{}
	}
	maps.Copy(approval.Agreed, store.CloneMap(answer.Change))
}

func sameValue(left, right any) bool {
	a, leftNumber := number(left)
	b, rightNumber := number(right)
	if leftNumber && rightNumber {
		return a == b
	}
	return reflect.DeepEqual(left, right)
}

func statusAfter(approval *store.Approval, answer store.Answer) string {
	if answer.Decision == store.ApprovalDeclined {
		return store.ApprovalDeclined
	}
	if len(approval.Answers) >= approval.Count {
		return store.ApprovalApproved
	}
	return store.ApprovalPending
}
