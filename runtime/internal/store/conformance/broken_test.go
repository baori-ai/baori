package conformance

import (
	"errors"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

var errBroken = errors.New("broken on purpose")

// broken is a store that breaks one call: from its nth time on, the call fails, or answers nothing with no error.
type broken struct {
	store.Store
	call  string
	from  int
	fails bool
	mu    sync.Mutex
	seen  int
}

// hit counts a call and says whether it breaks, and gives the error it breaks with.
func (b *broken) hit(call string) (bool, error) {
	if call != b.call {
		return false, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seen++
	if b.seen < b.from {
		return false, nil
	}
	if b.fails {
		return true, errBroken
	}
	return true, nil
}

// calls names every call broken can break.
func calls() []string {
	return []string{
		"CreateRun",
		"UpdateRun",
		"Runs",
		"SaveStep",
		"LoadRun",
		"AppendEvent",
		"Events",
		"CreateOperation",
		"UpdateOperation",
		"Unresolved",
		"Unanswered",
		"ClaimUnique",
		"CreateApproval",
		"AnswerApproval",
		"PendingApprovals",
		"Approval",
		"ExpireApproval",
		"NudgeApproval",
		"SaveOutbox",
		"Outbox",
		"Repeat",
		"SaveRepeat",
		"ClaimRepeat",
		"SettleRepeat",
		"ForgetRepeat",
		"TakeToken",
		"SaveCard",
		"Cards",
		"TagSubject",
		"RunsAbout",
		"EraseContent",
	}
}

func (b *broken) CreateRun(r store.Run) error {
	if broke, err := b.hit("CreateRun"); broke {
		return err
	}
	return b.Store.CreateRun(r)
}

func (b *broken) UpdateRun(r store.Run) error {
	if broke, err := b.hit("UpdateRun"); broke {
		return err
	}
	return b.Store.UpdateRun(r)
}

func (b *broken) Runs(status string) ([]store.Run, error) {
	if broke, err := b.hit("Runs"); broke {
		return nil, err
	}
	return b.Store.Runs(status)
}

func (b *broken) SaveStep(runID, path string, r store.StepResult) error {
	if broke, err := b.hit("SaveStep"); broke {
		return err
	}
	return b.Store.SaveStep(runID, path, r)
}

func (b *broken) LoadRun(runID string) (store.Run, []store.StepResult, error) {
	if broke, err := b.hit("LoadRun"); broke {
		return store.Run{}, nil, err
	}
	return b.Store.LoadRun(runID)
}

func (b *broken) AppendEvent(runID string, e store.Event) (int, error) {
	if broke, err := b.hit("AppendEvent"); broke {
		return 0, err
	}
	return b.Store.AppendEvent(runID, e)
}

func (b *broken) Events(runID string, from int) ([]store.Event, error) {
	if broke, err := b.hit("Events"); broke {
		return nil, err
	}
	return b.Store.Events(runID, from)
}

func (b *broken) CreateOperation(o store.Operation) error {
	if broke, err := b.hit("CreateOperation"); broke {
		return err
	}
	return b.Store.CreateOperation(o)
}

func (b *broken) UpdateOperation(id string, outcome store.Outcome) error {
	if broke, err := b.hit("UpdateOperation"); broke {
		return err
	}
	return b.Store.UpdateOperation(id, outcome)
}

func (b *broken) Unanswered(runID string) ([]store.Operation, error) {
	if broke, err := b.hit("Unanswered"); broke {
		return nil, err
	}
	return b.Store.Unanswered(runID)
}

func (b *broken) Unresolved(runID string) ([]store.Operation, error) {
	if broke, err := b.hit("Unresolved"); broke {
		return nil, err
	}
	return b.Store.Unresolved(runID)
}

func (b *broken) ClaimUnique(tool string, key []string, opID string) (bool, error) {
	if broke, err := b.hit("ClaimUnique"); broke {
		return false, err
	}
	return b.Store.ClaimUnique(tool, key, opID)
}

func (b *broken) CreateApproval(a store.Approval) error {
	if broke, err := b.hit("CreateApproval"); broke {
		return err
	}
	return b.Store.CreateApproval(a)
}

func (b *broken) AnswerApproval(id string, a store.Answer) (store.Approval, error) {
	if broke, err := b.hit("AnswerApproval"); broke {
		return store.Approval{}, err
	}
	return b.Store.AnswerApproval(id, a)
}

func (b *broken) PendingApprovals() ([]store.Approval, error) {
	if broke, err := b.hit("PendingApprovals"); broke {
		return nil, err
	}
	return b.Store.PendingApprovals()
}

func (b *broken) Approval(id string) (store.Approval, error) {
	if broke, err := b.hit("Approval"); broke {
		return store.Approval{}, err
	}
	return b.Store.Approval(id)
}

func (b *broken) ExpireApproval(id string, at time.Time) (store.Approval, bool, error) {
	if broke, err := b.hit("ExpireApproval"); broke {
		return store.Approval{}, false, err
	}
	return b.Store.ExpireApproval(id, at)
}

func (b *broken) NudgeApproval(id string, at time.Time) (store.Approval, []string, error) {
	if broke, err := b.hit("NudgeApproval"); broke {
		return store.Approval{}, nil, err
	}
	return b.Store.NudgeApproval(id, at)
}

func (b *broken) SaveOutbox(m store.Message) error {
	if broke, err := b.hit("SaveOutbox"); broke {
		return err
	}
	return b.Store.SaveOutbox(m)
}

func (b *broken) Outbox() ([]store.Message, error) {
	if broke, err := b.hit("Outbox"); broke {
		return nil, err
	}
	return b.Store.Outbox()
}

func (b *broken) Repeat(scope, key string, now time.Time) (store.Repeat, bool, error) {
	if broke, err := b.hit("Repeat"); broke {
		return store.Repeat{}, false, err
	}
	return b.Store.Repeat(scope, key, now)
}

func (b *broken) SaveRepeat(r store.Repeat) error {
	if broke, err := b.hit("SaveRepeat"); broke {
		return err
	}
	return b.Store.SaveRepeat(r)
}

func (b *broken) ClaimRepeat(claim store.Repeat, now time.Time) (store.Repeat, bool, error) {
	if broke, err := b.hit("ClaimRepeat"); broke {
		return store.Repeat{}, false, err
	}
	return b.Store.ClaimRepeat(claim, now)
}

func (b *broken) SettleRepeat(r store.Repeat, lease time.Time) (bool, error) {
	if broke, err := b.hit("SettleRepeat"); broke {
		return false, err
	}
	return b.Store.SettleRepeat(r, lease)
}

func (b *broken) ForgetRepeat(scope, key string, lease time.Time) error {
	if broke, err := b.hit("ForgetRepeat"); broke {
		return err
	}
	return b.Store.ForgetRepeat(scope, key, lease)
}

func (b *broken) TakeToken(take store.Take) (store.Taken, error) {
	if broke, err := b.hit("TakeToken"); broke {
		return store.Taken{}, err
	}
	return b.Store.TakeToken(take)
}

func (b *broken) SaveCard(c store.Card) error {
	if broke, err := b.hit("SaveCard"); broke {
		return err
	}
	return b.Store.SaveCard(c)
}

func (b *broken) Cards(approvalID string) ([]store.Card, error) {
	if broke, err := b.hit("Cards"); broke {
		return nil, err
	}
	return b.Store.Cards(approvalID)
}

func (b *broken) TagSubject(runID, subject string) error {
	if broke, err := b.hit("TagSubject"); broke {
		return err
	}
	return b.Store.TagSubject(runID, subject)
}

func (b *broken) RunsAbout(subject string) ([]store.Run, error) {
	if broke, err := b.hit("RunsAbout"); broke {
		return nil, err
	}
	return b.Store.RunsAbout(subject)
}

func (b *broken) EraseContent(runID string) error {
	if broke, err := b.hit("EraseContent"); broke {
		return err
	}
	return b.Store.EraseContent(runID)
}
