package memory

import (
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// firstRevision is not zero, so an answer that names no revision can never match one.
const firstRevision = 1

// CreateApproval records a new approval.
func (m *Store) CreateApproval(approval store.Approval) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.approvals[approval.ID]; ok {
		return fmt.Errorf("approval %s: %w", approval.ID, store.ErrExists)
	}
	saved := cloneApproval(approval)
	saved.Revision = firstRevision
	m.approvals[approval.ID] = &saved
	m.apOrder = append(m.apOrder, approval.ID)
	return nil
}

// AnswerApproval takes one answer with an atomic compare-and-set per approver slot: the first answer in a slot wins,
// and the same person counts once. The answer must name the revision of the values its giver saw. A change voids the
// earlier approvals, which reopens their slots. The returned status leaves pending for exactly one answer: the one that
// completes the approval, by reaching the count or by declining.
func (m *Store) AnswerApproval(id string, a store.Answer) (store.Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	approval, ok := m.approvals[id]
	if !ok {
		return store.Approval{}, fmt.Errorf("approval %s: %w", id, store.ErrNotFound)
	}
	answer, err := admit(approval, a)
	if err != nil {
		return store.Approval{}, fmt.Errorf("approval %s: %w", id, err)
	}
	approval.Reopened = invalidatedSlots(approval, answer)
	if len(approval.Reopened) > 0 {
		approval.Answers = nil
	}
	approval.Answers = append(approval.Answers, answer)
	agree(approval, answer)
	approval.Status = statusAfter(approval, answer)
	return cloneApproval(*approval), nil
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

func checkChange(approval *store.Approval, change map[string]any) error {
	for name, value := range change {
		if !slices.Contains(approval.CanChange, name) {
			return fmt.Errorf("%w: %s", store.ErrNotChangeable, name)
		}
		if err := checkLimit(approval, name, value); err != nil {
			return err
		}
	}
	return nil
}

// checkLimit holds a change to what was proposed: a number stays between zero and it, so a change never grows the write
// in either direction. Text, a boolean or null over a value that is not a number has no order to break, so it passes.
// Anything else cannot be shown to stay in range: a number with nothing to compare it to, or a list or object, which
// could hold a higher number inside it.
func checkLimit(approval *store.Approval, name string, value any) error {
	baseline := proposedValue(approval, name)
	if limit, isNumber := number(baseline); isNumber {
		got, gotNumber := number(value)
		if gotNumber && inRange(got, limit) {
			return nil
		}
		return fmt.Errorf("%w: %s is %v and a change must lie between zero and that, not %v",
			store.ErrRaised, name, limit, value)
	}
	if isPlainValue(value) {
		return nil
	}
	return fmt.Errorf("%w: %s has no number to compare %v to", store.ErrRaised, name, value)
}

func inRange(got, limit float64) bool {
	return got >= min(0, limit) && got <= max(0, limit)
}

func proposedValue(approval *store.Approval, name string) any {
	if value, ok := approval.Proposed[name]; ok {
		return value
	}
	return approval.Shows[name]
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
	maps.Copy(approval.Agreed, cloneMap(answer.Change))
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

// PendingApprovals lists the approvals still waiting for answers, oldest first.
func (m *Store) PendingApprovals() ([]store.Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	pending := []store.Approval{}
	for _, id := range m.apOrder {
		if m.approvals[id].Status == store.ApprovalPending {
			pending = append(pending, cloneApproval(*m.approvals[id]))
		}
	}
	return pending, nil
}

func cloneApproval(approval store.Approval) store.Approval {
	copied := approval
	copied.Approvers = slices.Clone(approval.Approvers)
	copied.CanChange = slices.Clone(approval.CanChange)
	copied.Shows = cloneMap(approval.Shows)
	copied.Proposed = cloneMap(approval.Proposed)
	copied.Agreed = cloneMap(approval.Agreed)
	copied.Reopened = slices.Clone(approval.Reopened)
	copied.Answers = make([]store.Answer, len(approval.Answers))
	for i, a := range approval.Answers {
		copied.Answers[i] = a
		copied.Answers[i].Change = cloneMap(a.Change)
	}
	return copied
}
